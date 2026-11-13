package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// New Конструктор объекта сущности пакета.
func New() Interface {
	var obj *impl

	obj = &impl{
		bufLen:      bufLength,
		chanLen:     chanLength,
		bufInp:      &bytes.Buffer{},
		bufOut:      &bytes.Buffer{},
		bufErr:      &bytes.Buffer{},
		errSync:     new(sync.RWMutex),
		processSync: new(sync.Mutex),
		processWait: new(sync.WaitGroup),
	}
	obj.err = obj.init()

	return obj
}

// debug Вывод отладочного сообщения в режиме отладки.
func (run *impl) debug(format string, args ...any) {
	if !run.debugMode.Load() {
		return
	}
	println(fmt.Sprintf(format, args...))
}

// init Инициализатор объекта пакета.
// Функция вызывается так же при сбросе данных пакета, для переиспользования.
func (run *impl) init() (err error) {
	const (
		msgInitBeg = "инициализация пакета, начато"
		msgInitEnd = "инициализация пакета, завершено"
		errPipeInp = "создание трубы для STDIN прервано ошибкой: %s"
		errPipeOut = "создание трубы для STDOUT прервано ошибкой: %s"
		errPipeErr = "создание трубы для STDERR прервано ошибкой: %s"
	)

	run.debug(msgInitBeg)
	run.errSync.Lock()
	run.err = nil
	run.errSync.Unlock()
	run.cmd = run.cmd[:0]
	run.context = nil
	run.process.Store(nil)
	run.errSync.Lock()
	run.processStatus = nil
	run.errSync.Unlock()
	// Каналы взаимодействия с потоками.
	chanClose(run.stdInpCh)
	run.stdInpCh = make(chan []byte, run.chanLen)
	chanClose(run.stdOutCh)
	run.stdOutCh = make(chan []byte, run.chanLen)
	chanClose(run.stdErrCh)
	run.stdErrCh = make(chan []byte, run.chanLen)
	// Канал передачи сигнала о завершении вспомогательной горутины обработки данных.
	chanClose(run.doneData)
	run.doneData = make(chan struct{}, 1)
	// Каналы передачи сигнала о завершении вспомогательных горутин.
	chanClose(run.doneInp)
	run.doneInp = make(chan struct{}, 1)
	chanClose(run.doneOut)
	run.doneOut = make(chan struct{}, 1)
	chanClose(run.doneErr)
	run.doneErr = make(chan struct{}, 1)
	// Буферизированный канал для обработки события поступления новых данных в STDIN.
	chanClose(run.onNewData)
	run.onNewData = make(chan struct{}, run.chanLen)
	// Сброс буферов обмена данными.
	run.bufInp.Reset()
	run.bufOut.Reset()
	run.bufErr.Reset()
	// Каналы обмена данными потоков с внешними источниками и получателями.
	run.externalInpCh = nil
	chanClose(run.externalOutCh)
	run.externalOutCh = nil
	chanClose(run.externalErrCh)
	run.externalErrCh = nil
	// Потоки взаимодействия с запускаемым приложением.
	if run.pipeInpReader, run.pipeInpWriter, err = osPipe(); err != nil {
		err = fmt.Errorf(errPipeInp, err)
		return
	}
	if run.pipeOutReader, run.pipeOutWriter, err = osPipe(); err != nil {
		err = fmt.Errorf(errPipeOut, err)
		return
	}
	if run.pipeErrReader, run.pipeErrWriter, err = osPipe(); err != nil {
		err = fmt.Errorf(errPipeErr, err)
		return
	}
	// Атрибуты запуска приложения.
	run.attributes = &os.ProcAttr{}
	run.attributes.Files = make([]*os.File, 0, 3)
	run.attributes.Files = append(run.attributes.Files, run.pipeInpReader) // STDIN
	run.attributes.Files = append(run.attributes.Files, run.pipeOutWriter) // STDOUT
	run.attributes.Files = append(run.attributes.Files, run.pipeErrWriter) // STDERR
	run.debug(msgInitEnd)

	return
}

// Debug Установка режима отладки.
func (run *impl) Debug(isDebug bool) Interface {
	run.debugMode.Store(isDebug)

	return run
}

// Error Ошибка, возникшая в функции не возвращающей ошибки.
func (run *impl) Error() (err error) {
	run.errSync.RLock()
	err = run.err
	run.errSync.RUnlock()

	return
}

// Run Запуск приложения и возвращение из функции без ожидания завершения приложения.
// Если передан контекст не равный nil, тогда прерывание через контекст завершает работу приложения аналогично
// вызову функции Kill().
func (run *impl) Run(ctx context.Context, args ...string) Interface {
	const (
		errRunAlready = "процесс уже запущен, " +
			"либо пакет используется, выполните функцию Reset(), перед повторным использованием"
		errWorkdir  = "указана не доступная рабочая директория %q, ошибка: %s"
		errProg     = "не указана программа для запуска"
		errProgPath = "поиск программы %q прерван ошибкой: %s"
		errProc     = "выполнение процесса %q прервано ошибкой: %s"
		errCloseInp = "закрытие трубы STDIN прервано ошибкой: %s"
		errCloseOut = "закрытие трубы STDOUT прервано ошибкой: %s"
		errCloseErr = "закрытие трубы STDERR прервано ошибкой: %s"
		msgGoBeg    = "запуск вспомогательных горутин, начат"
		msgGoEnd    = "запуск вспомогательных горутин, окончен"
		msgProc     = "запуск процесса: %s"
	)
	var (
		err            error
		proc           string
		process        *os.Process
		doneBeg        chan struct{}
		processContext context.Context    // Контекст завершения вспомогательной горутины обработки данных.
		processCancel  context.CancelFunc // Функция завершения вспомогательной горутины обработки данных.
	)

	// Проверка состояния пакета.
	run.processSync.Lock()
	defer run.processSync.Unlock()
	if run.process.Load() != nil {
		run.err = fmt.Errorf(errRunAlready)
		return run
	}
	run.errSync.Lock()
	run.processStatus = nil
	run.errSync.Unlock()
	// Если была ошибка в процессе инициализации, возвращаем её сейчас.
	if run.err != nil {
		return run
	}
	run.context = ctx
	if run.context != nil {
		processContext, processCancel = context.WithCancel(run.context)
	} else {
		processContext, processCancel = context.WithCancel(context.Background())
	}
	// Проверка рабочей директории.
	if run.attributes.Dir != "" {
		if _, run.err = os.Stat(run.attributes.Dir); run.err != nil {
			run.err = fmt.Errorf(errWorkdir, run.attributes.Dir, run.err)
			processCancel()
			return run
		}
	}
	// Проверка запускаемой программы.
	if len(args) == 0 {
		run.err = errors.New(errProg)
		processCancel()
		return run
	}
	if proc = run.LookPath(args[0]); run.err != nil {
		run.err = fmt.Errorf(errProgPath, args[0], run.err)
		processCancel()
		return run
	}
	// Запуск вспомогательных горутин с контролем того что они уже запустились и работают.
	doneBeg = make(chan struct{})
	run.debug(msgGoBeg)
	// STDIN
	go run.goWriter(doneBeg, run.doneInp, run.pipeInpWriter, run.stdInpCh)
	<-doneBeg // Ожидание гарантированного старта горутины.
	// STDOUT
	go run.goReader(doneBeg, run.doneOut, run.stdOutCh, run.pipeOutReader)
	<-doneBeg // Ожидание гарантированного старта горутины.
	// STDERR
	go run.goReader(doneBeg, run.doneErr, run.stdErrCh, run.pipeErrReader)
	<-doneBeg // Ожидание гарантированного старта горутины.
	run.debug(msgGoEnd)
	// Запуск процесса.
	run.cmd = make([]string, 0, len(args))
	run.cmd = append([]string{proc}, args[1:]...)
	run.debug(msgProc, strings.Join(run.cmd, " "))
	if process, run.err = os.StartProcess(proc, run.cmd, run.attributes); run.err != nil {
		run.err = fmt.Errorf(errProc, proc, run.err)
		processCancel()
		// Завершение вспомогательных горутин, запущенных до создания процесса.
		chanClose(run.stdInpCh)
		if err = run.pipeInpReader.Close(); err != nil { // STDIN
			run.debug(errCloseInp, err)
		}
		if err = run.pipeOutWriter.Close(); err != nil { // STDOUT
			run.debug(errCloseOut, err)
		}
		if err = run.pipeErrWriter.Close(); err != nil { // STDERR
			run.debug(errCloseErr, err)
		}
		return run
	}
	run.process.Store(process)
	// Запуск вспомогательной горутины обработки данных.
	go run.goProcessData(doneBeg, run.doneData, processContext)
	<-doneBeg
	// Запуск вспомогательной горутины ожидания завершения процесса.
	run.processWait.Add(1)
	go run.goProcessWait(doneBeg, processCancel)
	<-doneBeg
	chanClose(doneBeg)

	return run
}

// RunWait Запуск приложения и ожидание завершения приложения.
// Если передан контекст не равный nil, тогда прерывание через контекст завершает работу приложения аналогично
// вызову функции Kill().
func (run *impl) RunWait(ctx context.Context, args ...string) (ret *os.ProcessState, err error) {
	if err = run.
		Run(ctx, args...).
		Error(); err != nil {
		return
	}
	ret, err = run.Wait()

	return
}

// Wait Ожидание завершения ранее запущенного приложения.
func (run *impl) Wait() (ret *os.ProcessState, err error) {
	var started bool

	run.errSync.RLock()
	started = run.process.Load() != nil || run.processStatus != nil
	run.errSync.RUnlock()
	if !started {
		err = errProcessNotRunning
		return
	}
	run.processWait.Wait()
	run.errSync.RLock()
	ret, err = run.processStatus, run.err
	run.errSync.RUnlock()

	return
}

// LookPath Выполнение одноимённой утилиты exec.LookPath(), чтобы была под рукой.
// Ошибку выполнения функции можно получить через Error().
func (run *impl) LookPath(proc string) (ret string) {
	ret, run.err = exec.LookPath(proc)

	return
}

// Pid Возвращает PID процесса. Если процесс не был запущен, возвращается -1.
func (run *impl) Pid() (ret int) {
	var proc *os.Process

	ret = -1
	if proc = run.process.Load(); proc != nil {
		ret = proc.Pid
	}

	return
}

// Signal Отправка сигнала ранее запущенному приложению.
func (run *impl) Signal(sig os.Signal) (err error) {
	var proc *os.Process

	if proc = run.process.Load(); proc == nil {
		err = errProcessNotRunning
		return
	}
	err = proc.Signal(sig)

	return
}

// Kill Завершение ранее запущенного приложения.
func (run *impl) Kill() (err error) {
	var proc *os.Process

	if proc = run.process.Load(); proc == nil {
		err = errProcessNotRunning
		return
	}
	err = proc.Kill()

	return
}

// Release Освобождение всех ресурсов запущенного приложения.
// Release необходимо выполнять только в случае если Wait() не работает.
func (run *impl) Release() (err error) {
	var proc *os.Process

	if proc = run.process.Load(); proc == nil {
		err = errProcessNotRunning
		return
	}
	// Совместный вызов Release() и Wait() для процесса не допускается пакетом os,
	// ожидание завершения внутреннего ожидания процесса пакетом.
	run.processWait.Wait()
	err = proc.Release()

	return
}

// Reset Завершение приложения, если оно было запущено, сброс всех настроек и подготовка пакета для
// повторного использования.
func (run *impl) Reset() Interface {
	const (
		tryCount   = 4
		msgSigTerm = "передача процессу %d сигнала SIGTERM (#16)"
		msgSigKill = "передача процессу %d сигнала SIGKILL (#9)"
		msgRelease = "освобождение процесса %d"
		errRelease = "освобождение процесса %d прервано ошибкой: %s"
	)
	var (
		err  error
		proc *os.Process
		try  uint
		pid  int
	)

	// Завершение процесса сигналом SIGTERM.
	if proc = run.process.Load(); proc != nil {
		pid = proc.Pid
		if proc, err = os.FindProcess(pid); err == nil {
			run.debug(msgSigTerm, pid)
			for try = 0; try < tryCount && err == nil; try++ {
				err = proc.Signal(syscall.SIGTERM)
				<-time.After(time.Second)
			}
		}
	}
	// Принудительное завершение процесса сигналом SIGKILL.
	if proc = run.process.Load(); proc != nil {
		pid = proc.Pid
		if proc, err = os.FindProcess(pid); err == nil {
			run.debug(msgSigKill, pid)
			for try = 0; try < tryCount/2 && err == nil; try++ {
				err = proc.Kill()
				<-time.After(time.Second)
			}
		}
	}
	// Освобождение ресурсов процесса.
	if proc = run.process.Load(); proc != nil {
		pid = proc.Pid
		run.debug(msgRelease, pid)
		if err = run.Release(); err != nil {
			run.debug(errRelease, pid, err)
		}
	}
	// Барьер: ожидание завершения вспомогательной горутины goProcessWait и всех вспомогательных горутин.
	run.processWait.Wait()
	run.debugMode.Store(false)
	run.err = run.init()

	return run
}
