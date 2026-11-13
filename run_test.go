package run

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// commandAvailable Пропуск теста, если указанная команда отсутствует в системе.
func commandAvailable(t *testing.T, name string) {
	const tplCommandNotFound = "команда %q не найдена в системе, тест пропущен"

	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf(tplCommandNotFound, name)
	}
}

// TestNew Проверка конструктора объекта пакета.
func TestNew(t *testing.T) {
	const (
		tplObjectNil = "New() вернул nil"
		tplErrorNot  = "New(): ожидалась ошибка nil, получена: %v"
	)
	var obj Interface

	if obj = New(); obj == nil {
		t.Fatal(tplObjectNil)
	}
	if err := obj.Error(); err != nil {
		t.Errorf(tplErrorNot, err)
	}
}

// TestDebug Проверка установки режима отладки.
func TestDebug(t *testing.T) {
	const tplNotSame = "Debug() вернул объект отличный от исходного"

	var obj Interface

	obj = New()
	if obj.Debug(true) != obj {
		t.Error(tplNotSame)
	}
}

// TestError Проверка получения ошибки функции не возвращающей ошибку.
func TestError(t *testing.T) {
	const (
		tplNoError  = "LookPath(): ожидалась ошибка, получена nil"
		tplErrorNil = "Error(): ожидалась ошибка, получена nil"
	)

	var obj Interface

	obj = New()
	obj.LookPath("команда-которой-точно-нет-в-системе-12345")
	if obj.Error() == nil {
		t.Error(tplNoError)
	}
	if New().Error() != nil {
		t.Error(tplErrorNil)
	}
}

// TestLookPath Проверка поиска исполняемого файла программы.
func TestLookPath(t *testing.T) {
	const (
		tplPathEmpty = "LookPath(%q): ожидался путь к программе, получена пустая строка"
		tplErrorNot  = "LookPath(%q): ожидалась ошибка nil, получена: %v"
	)

	var (
		obj Interface
		ret string
	)

	commandAvailable(t, "echo")
	obj = New()
	if ret = obj.LookPath("echo"); ret == "" {
		t.Errorf(tplPathEmpty, "echo")
	}
	if err := obj.Error(); err != nil {
		t.Errorf(tplErrorNot, "echo", err)
	}
}

// TestLookPathError Проверка ошибки поиска отсутствующей программы.
func TestLookPathError(t *testing.T) {
	const (
		name       = "команда-которой-точно-нет-в-системе-12345"
		tplNoError = "LookPath(%q): ожидалась ошибка, получена nil"
	)

	var obj Interface

	obj = New()
	if obj.LookPath(name) != "" {
		t.Errorf(tplNoError, name)
	}
	if obj.Error() == nil {
		t.Errorf(tplNoError, name)
	}
}

// TestCommandNotRunning Проверка команды при незапущенном процессе.
func TestCommandNotRunning(t *testing.T) {
	const tplNotNil = "Command(): ожидалось значение nil, получено: %v"

	var ret []string

	if ret = New().Command(); ret != nil {
		t.Errorf(tplNotNil, ret)
	}
}

// TestWaitWithoutRun Проверка ожидания завершения незапущенного процесса.
func TestWaitWithoutRun(t *testing.T) {
	const tplNoError = "Wait(): ожидалась ошибка, получена nil"

	var err error

	if _, err = New().Wait(); err == nil {
		t.Error(tplNoError)
	} else if !errors.Is(err, errProcessNotRunning) {
		t.Errorf("Wait(): ожидалась ошибка errProcessNotRunning, получена: %v", err)
	}
}

// TestPidWithoutRun Проверка получения PID незапущенного процесса.
func TestPidWithoutRun(t *testing.T) {
	const (
		tplWrongPid = "Pid(): ожидался PID -1, получен: %d"
	)

	var ret int

	if ret = New().Pid(); ret != -1 {
		t.Errorf(tplWrongPid, ret)
	}
}

// TestSignalWithoutRun Проверка отправки сигнала незапущенному процессу.
func TestSignalWithoutRun(t *testing.T) {
	const tplNoError = "Signal(): ожидалась ошибка, получена nil"

	var err error

	if err = New().Signal(syscall.SIGTERM); err == nil {
		t.Error(tplNoError)
	}
}

// TestKillWithoutRun Проверка завершения незапущенного процесса.
func TestKillWithoutRun(t *testing.T) {
	const tplNoError = "Kill(): ожидалась ошибка, получена nil"

	var err error

	if err = New().Kill(); err == nil {
		t.Error(tplNoError)
	}
}

// TestReleaseWithoutRun Проверка освобождения ресурсов незапущенного процесса.
func TestReleaseWithoutRun(t *testing.T) {
	const tplNoError = "Release(): ожидалась ошибка, получена nil"

	var err error

	if err = New().Release(); err == nil {
		t.Error(tplNoError)
	}
}

// TestRunWithoutProgram Проверка запуска без указания программы.
func TestRunWithoutProgram(t *testing.T) {
	const tplNoError = "Run(): ожидалась ошибка, получена nil"

	var obj Interface

	obj = New()
	if obj.Run(nil).Error() == nil {
		t.Error(tplNoError)
	}
}

// TestRunProgramNotFound Проверка запуска отсутствующей программы.
func TestRunProgramNotFound(t *testing.T) {
	const tplNoError = "Run(): ожидалась ошибка, получена nil"

	var obj Interface

	obj = New()
	if obj.Run(nil, "команда-которой-точно-нет-в-системе-12345").Error() == nil {
		t.Error(tplNoError)
	}
}

// TestRunExecError Проверка ошибки выполнения найденной, но неисполняемой программы.
func TestRunExecError(t *testing.T) {
	const tplNoError = "Run(): ожидалась ошибка, получена nil"

	var (
		obj  Interface
		file *os.File
		err  error
	)

	file, err = os.CreateTemp(t.TempDir(), "program-*.sh")
	if err != nil {
		t.Fatalf("CreateTemp(): ожидалась ошибка nil, получена: %v", err)
	}
	defer func() { _ = file.Close() }()
	if _, err = file.WriteString("#!/интерпретатор-которого-точно-нет-в-системе-12345\n"); err != nil {
		t.Fatalf("WriteString(): ожидалась ошибка nil, получена: %v", err)
	}
	if err = file.Chmod(0o755); err != nil {
		t.Fatalf("Chmod(): ожидалась ошибка nil, получена: %v", err)
	}
	obj = New()
	if err = obj.Run(nil, file.Name()).Error(); err == nil {
		t.Error(tplNoError)
	}
	if _, err = New().RunWait(nil, file.Name()); err == nil {
		t.Error(tplNoError)
	}
}

// TestRunBadWorkdir Проверка запуска с недоступной рабочей директорией.
func TestRunBadWorkdir(t *testing.T) {
	const (
		tplNoError     = "Run(): ожидалась ошибка, получена nil"
		tplWrongError  = "Run(): в ошибке ожидался текст %q, получена ошибка: %v"
		textBadWorkdir = "не доступная рабочая директория"
	)

	var (
		obj  Interface
		path string
		err  error
	)

	commandAvailable(t, "echo")
	obj = New()
	path = "/директория-которой-точно-нет-в-системе-12345"
	obj.WorkingDirectory(path)
	if err = obj.Run(nil, "echo").Error(); err == nil {
		t.Error(tplNoError)
	} else if !strings.Contains(err.Error(), textBadWorkdir) {
		t.Errorf(tplWrongError, textBadWorkdir, err)
	}
}

// TestRunAlreadyRunning Проверка повторного запуска при занятом процессе.
// Проверка выполняется с процессом несуществующего идентификатора,
// запуск второго процесса при работающем первом является гонкой с планировщиком.
func TestRunAlreadyRunning(t *testing.T) {
	const (
		tplNoError    = "Run(): ожидалась ошибка, получена nil"
		tplWrongError = "Run(): в ошибке ожидался текст %q, получена ошибка: %v"
		textAlready   = "процесс уже запущен"
	)

	var obj *impl

	commandAvailable(t, "echo")
	obj = New().(*impl)
	// Процесс с несуществующим идентификатором занимает объект без запуска вспомогательных горутин.
	obj.process.Store(&os.Process{Pid: 99999999})
	if err := obj.Run(nil, "echo").Error(); err == nil {
		t.Error(tplNoError)
	} else if !strings.Contains(err.Error(), textAlready) {
		t.Errorf(tplWrongError, textAlready, err)
	}
}

// TestRunAndWait Проверка запуска процесса без ожидания и последующего ожидания завершения.
func TestRunAndWait(t *testing.T) {
	const tplErrorNot = "Wait(): ожидалась ошибка nil, получена: %v"

	var (
		obj *impl
		st  *os.ProcessState
		err error
	)

	commandAvailable(t, "sleep")
	obj = New().(*impl)
	if err = obj.Run(context.Background(), "sleep", "1").Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	if st, err = obj.Wait(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if st == nil || !st.Success() {
		t.Errorf("Wait(): ожидался успешный статус завершения, получен: %v", st)
	}
}

// TestRunWait Проверка запуска процесса с ожиданием завершения.
func TestRunWait(t *testing.T) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		st  *os.ProcessState
		err error
	)

	commandAvailable(t, "echo")
	obj = New()
	if st, err = obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if st == nil || !st.Success() {
		t.Errorf("RunWait(): ожидался успешный статус завершения, получен: %v", st)
	}
	if out := string(obj.StdOut()); out != "hello\n" {
		t.Errorf("StdOut(): ожидалось %q, получено: %q", "hello\n", out)
	}
}

// TestRunWaitExitCode Проверка кода завершения процесса.
func TestRunWaitExitCode(t *testing.T) {
	const tplWrongCode = "ExitCode(): ожидался код завершения %d, получен: %d"

	var (
		obj *impl
		st  *os.ProcessState
		err error
	)

	commandAvailable(t, "sh")
	obj = New().(*impl)
	if st, err = obj.RunWait(nil, "sh", "-c", "exit 3"); err != nil {
		t.Fatalf("RunWait(): ожидалась ошибка nil, получена: %v", err)
	}
	if st.ExitCode() != 3 {
		t.Errorf(tplWrongCode, 3, st.ExitCode())
	}
}

// TestRunWaitFrequent Проверка отсутствия ложной ошибки при частом запуске коротких процессов.
func TestRunWaitFrequent(t *testing.T) {
	const tplErrorNot = "итерация %d: RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "true")
	obj = New()
	for i := 0; i < 25; i++ {
		if _, err = obj.RunWait(nil, "true"); err != nil {
			t.Fatalf(tplErrorNot, i, err)
		}
		obj.Reset()
	}
}

// TestRunContextCancel Проверка завершения процесса через контекст.
func TestRunContextCancel(t *testing.T) {
	const tplErrorNot = "Wait(): ожидалась ошибка nil, получена: %v"

	var (
		ctx    context.Context
		cancel context.CancelFunc
		obj    Interface
		st     *os.ProcessState
		err    error
	)

	commandAvailable(t, "sleep")
	ctx, cancel = context.WithCancel(context.Background())
	obj = New()
	if err = obj.Run(ctx, "sleep", "30").Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	cancel()
	if st, err = obj.Wait(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if st == nil {
		t.Error("Wait(): ожидался статус завершения, получен nil")
	}
}

// TestSignal Проверка отправки сигнала запущенному процессу.
func TestSignal(t *testing.T) {
	const tplErrorNot = "Signal(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		st  *os.ProcessState
		err error
	)

	commandAvailable(t, "sleep")
	obj = New()
	if err = obj.Run(nil, "sleep", "30").Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	defer func() { obj.Reset() }()
	if obj.Pid() <= 0 {
		t.Errorf("Pid(): ожидался положительный PID, получен: %d", obj.Pid())
	}
	if err = obj.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if st, err = obj.Wait(); err != nil {
		t.Fatalf("Wait(): ожидалась ошибка nil, получена: %v", err)
	}
	if ws, ok := st.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() {
		t.Errorf("Wait(): ожидался статус завершения по сигналу, получен: %v", st)
	}
}

// TestKill Проверка принудительного завершения запущенного процесса.
func TestKill(t *testing.T) {
	const tplErrorNot = "Kill(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		st  *os.ProcessState
		err error
	)

	commandAvailable(t, "sleep")
	obj = New()
	if err = obj.Run(nil, "sleep", "30").Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	defer func() { obj.Reset() }()
	if err = obj.Kill(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if st, err = obj.Wait(); err != nil {
		t.Fatalf("Wait(): ожидалась ошибка nil, получена: %v", err)
	}
	if ws, ok := st.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() {
		t.Errorf("Wait(): ожидался статус завершения по сигналу, получен: %v", st)
	}
}

// TestRelease Проверка освобождения ресурсов запущенного процесса.
// После вызова Release ожидание Wait() для процесса не работает, поэтому в тесте
// используется короткий процесс, завершающийся самостоятельно.
func TestRelease(t *testing.T) {
	const tplErrorNot = "Release(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "sleep")
	obj = New()
	if err = obj.Run(nil, "sleep", "2").Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	defer func() { obj.Reset() }()
	if err = obj.Release(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
}

// TestReset Проверка сброса состояния незапущенного объекта.
func TestReset(t *testing.T) {
	const (
		tplErrorNot = "Reset(): ожидалась ошибка nil, получена: %v"
		tplWrongPid = "Pid(): ожидался PID -1, получен: %d"
	)

	var (
		obj *impl
		err error
	)

	obj = New().(*impl)
	obj.Debug(true)
	obj = obj.Reset().(*impl)
	if err = obj.Error(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if obj.Pid() != -1 {
		t.Errorf(tplWrongPid, obj.Pid())
	}
}

// TestResetReuse Проверка повторного использования объекта после сброса состояния.
func TestResetReuse(t *testing.T) {
	const tplErrorNot = "итерация %d: RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "echo")
	obj = New()
	for i := 0; i < 3; i++ {
		if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
			t.Fatalf(tplErrorNot, i, err)
		}
		obj.Reset()
	}
}

// TestResetRunningProcess Проверка сброса состояния при работающем процессе игнорирующем сигнал SIGTERM.
func TestResetRunningProcess(t *testing.T) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj      Interface
		marker   string
		deadline time.Time
		err      error
	)

	commandAvailable(t, "sh")
	marker = t.TempDir() + "/ready"
	obj = New()
	// Процесс игнорирует сигнал SIGTERM, для проверки сценария завершения через сигнал SIGKILL.
	// Файл-маркер создаётся после установки обработчика игнорирования сигнала.
	if err = obj.Run(nil, "sh", "-c", `trap "" TERM; echo ok > "`+marker+`"; while :; do sleep 1; done`).Error(); err != nil {
		t.Fatalf("Run(): ожидалась ошибка nil, получена: %v", err)
	}
	// Ожидание гарантированной установки обработчика игнорирования сигнала SIGTERM.
	deadline = time.Now().Add(5 * time.Second)
	for {
		if _, err = os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("процесс не перешёл в состояние готовности за отведённое время")
		}
		time.Sleep(20 * time.Millisecond)
	}
	obj.Reset()
	if err = obj.Error(); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if obj.Pid() != -1 {
		t.Errorf("Pid(): ожидался PID -1, получен: %d", obj.Pid())
	}
	// Проверка повторного использования объекта после сброса состояния.
	if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
}

// TestResetFakeProcess Проверка сценариев сброса состояния для процесса недоступного для сигналов.
func TestResetFakeProcess(t *testing.T) {
	const tplErrorNot = "Reset(): ожидалась ошибка nil, получена: %v"

	var obj *impl

	obj = New().(*impl)
	// Процесс с несуществующим идентификатором недоступен для сигналов SIGTERM и SIGKILL.
	obj.process.Store(&os.Process{Pid: 99999999})
	obj.Reset()
	if err := obj.Error(); err != nil {
		t.Errorf(tplErrorNot, err)
	}
	if obj.Pid() != -1 {
		t.Errorf("Pid(): ожидался PID -1, получен: %d", obj.Pid())
	}
}

// TestInitPipeErrors Проверка ошибок создания труб потоков данных.
func TestInitPipeErrors(t *testing.T) {
	const (
		tplNoError  = "New(): ожидалась ошибка создания трубы, получена nil"
		tplWrongErr = "New(): в ошибке ожидался текст %q, получена ошибка: %v"
		tplRunNoErr = "Run(): ожидалась ошибка инициализации, получена nil"
	)

	var (
		saved   func() (*os.File, *os.File, error)
		streams []string
		obj     Interface
		err     error
		i       int
	)

	saved = osPipe
	streams = []string{"", "STDIN", "STDOUT", "STDERR"}
	defer func() { osPipe = saved }()
	// Последовательная проверка ошибок создания труб STDIN, STDOUT и STDERR.
	for i = 1; i <= 3; i++ {
		var (
			calls int
			fail  int
		)
		fail = i
		osPipe = func() (*os.File, *os.File, error) {
			calls++
			if calls == fail {
				return nil, nil, os.ErrClosed
			}
			return os.Pipe()
		}
		if obj = New(); obj.Error() == nil {
			t.Fatalf(tplNoError)
		}
		if err = obj.Error(); !strings.Contains(err.Error(), streams[i]) {
			t.Errorf(tplWrongErr, streams[i], err)
		}
	}
	// Проверка возврата ошибки инициализации при повторном запуске.
	osPipe = func() (*os.File, *os.File, error) { return nil, nil, os.ErrClosed }
	obj = New()
	if err = obj.Run(nil, "echo").Error(); err == nil {
		t.Error(tplRunNoErr)
	}
}

// TestCommand Проверка получения запущенной команды.
func TestCommand(t *testing.T) {
	const tplWrongCmd = "Command(): ожидалось %d аргумента команды, получено: %d"

	var (
		obj *impl
		cmd []string
	)

	commandAvailable(t, "echo")
	obj = New().(*impl)
	if _, err := obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf("RunWait(): ожидалась ошибка nil, получена: %v", err)
	}
	if cmd = obj.Command(); len(cmd) != 2 {
		t.Fatalf(tplWrongCmd, 2, len(cmd))
	}
	if cmd[1] != "hello" {
		t.Errorf("Command(): ожидался аргумент %q, получен: %q", "hello", cmd[1])
	}
}

// TestDebugMode Проверка работы пакета в режиме отладки.
func TestDebugMode(t *testing.T) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "echo")
	obj = New().Debug(true)
	if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
}

// TestGoroutineLeak Проверка отсутствия утечки горутин при многократном запуске процессов.
func TestGoroutineLeak(t *testing.T) {
	const (
		tplErrorNot = "итерация %d: RunWait(): ожидалась ошибка nil, получена: %v"
		tplLeak     = "утечка горутин: до=%d после=%d, допустимый прирост %d"
		cycles      = 25
		limit       = 4
	)

	var (
		before, after int
		obj           Interface
		err           error
	)

	commandAvailable(t, "echo")
	obj = New()
	// Прогрев: выполнение одного цикла до измерения количества горутин.
	if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, 0, err)
	}
	obj.Reset()
	before = runtime.NumGoroutine()
	for i := 0; i < cycles; i++ {
		if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
			t.Fatalf(tplErrorNot, i, err)
		}
		obj.Reset()
	}
	// Ожидание завершения вспомогательных горутин последнего цикла.
	time.Sleep(100 * time.Millisecond)
	after = runtime.NumGoroutine()
	if after-before > limit {
		t.Errorf(tplLeak, before, after, limit)
	}
}

// TestMemoryLeak Проверка отсутствия утечки памяти при многократной передаче данных процессу.
func TestMemoryLeak(t *testing.T) {
	const (
		tplErrorNot = "итерация %d: RunWait(): ожидалась ошибка nil, получена: %v"
		tplLeak     = "утечка памяти: прирост HeapInuse %d байт, допустимо не более %d"
		sizeArg     = "8192"
		cycles      = 100
		limit       = 4 << 20
	)

	var (
		before, after runtime.MemStats
		obj           Interface
		data          []byte
		growth        int64
		err           error
	)

	commandAvailable(t, "head")
	data = bytes.Repeat([]byte{42}, 8*1024)
	obj = New()
	// Прогрев: выполнение одного цикла до измерения объёма кучи.
	obj.StdIn(data)
	if _, err = obj.RunWait(nil, "head", "-c", sizeArg); err != nil {
		t.Fatalf(tplErrorNot, 0, err)
	}
	obj.Reset()
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < cycles; i++ {
		obj.StdIn(data)
		if _, err = obj.RunWait(nil, "head", "-c", sizeArg); err != nil {
			t.Fatalf(tplErrorNot, i, err)
		}
		obj.Reset()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	growth = int64(after.HeapInuse) - int64(before.HeapInuse)
	if growth > limit {
		t.Errorf(tplLeak, growth, limit)
	}
}

// commandAvailableBench Пропуск benchmark, если указанная команда отсутствует в системе.
func commandAvailableBench(b *testing.B, name string) {
	const tplCommandNotFound = "команда %q не найдена в системе, benchmark пропущен"

	var err error

	b.Helper()
	if _, err = exec.LookPath(name); err != nil {
		b.Skipf(tplCommandNotFound, name)
	}
}

// BenchmarkRunWait Замер полного цикла запуска процесса с ожиданием завершения и сбросом состояния.
func BenchmarkRunWait(b *testing.B) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		err error
	)

	commandAvailableBench(b, "echo")
	obj = New()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
			b.Fatalf(tplErrorNot, err)
		}
		obj.Reset()
	}
}

// BenchmarkStdInOut Замер пропускной способности передачи данных через буферы STDIN/STDOUT.
func BenchmarkStdInOut(b *testing.B) {
	const (
		tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"
		sizeArg     = "65536"
	)

	var (
		obj  Interface
		data []byte
		err  error
	)

	commandAvailableBench(b, "head")
	data = bytes.Repeat([]byte{42}, 64*1024)
	obj = New()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		obj.StdIn(data)
		b.StartTimer()
		if _, err = obj.RunWait(nil, "head", "-c", sizeArg); err != nil {
			b.Fatalf(tplErrorNot, err)
		}
		obj.Reset()
	}
}

// BenchmarkStdInCh Замер пропускной способности передачи данных через каналы STDIN/STDOUT.
func BenchmarkStdInCh(b *testing.B) {
	const (
		tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"
		sizeArg     = "65536"
	)

	var (
		obj  Interface
		ch   chan []byte
		data []byte
		err  error
	)

	commandAvailableBench(b, "head")
	data = bytes.Repeat([]byte{42}, 64*1024)
	obj = New()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		ch = make(chan []byte)
		obj.StdInCh(ch)
		go func(ch chan []byte) {
			ch <- data
			close(ch)
		}(ch)
		b.StartTimer()
		if _, err = obj.RunWait(nil, "head", "-c", sizeArg); err != nil {
			b.Fatalf(tplErrorNot, err)
		}
		obj.Reset()
	}
}
