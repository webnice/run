package run

import (
	"context"
	"errors"
	"os"
)

// bytesCopySlice Копирование среза байт в новый срез той же длины.
func (run *impl) bytesCopySlice(b []byte) (n int, ret []byte) {
	ret = make([]byte, len(b))
	n = copy(ret, b)

	return
}

// goReader Копирование данных из потока в канал.
func (run *impl) goReader(onBegCh chan<- struct{}, onEndCh chan<- struct{}, outputCh chan<- []byte, inputFh *os.File) {
	const errReaderClose = "закрытие канала чтения данных прервано ошибкой: %s"
	var (
		err error
		buf []byte
		n   int
		j   int
		tmp []byte
	)

	// Подготовка буфера и сигнал о гарантированном запуске горутины.
	buf = make([]byte, run.bufLen)
	chanSendSignal(onBegCh)
	// Чтение данных из потока до получения признака конца данных или ошибки чтения.
	for {
		n, err = inputFh.Read(buf)
		j, tmp = run.bytesCopySlice(buf[:n])
		chanSendData(outputCh, tmp[:j])
		if err != nil {
			break
		}
	}
	// Закрытие потока и сигнал о завершении горутины.
	if err = inputFh.Close(); err != nil {
		run.debug(errReaderClose, err)
	}
	chanClose(outputCh)
	chanSendSignal(onEndCh)
}

// goWriter Копирование данных из канала в поток.
func (run *impl) goWriter(onBegCh chan<- struct{}, onEndCh chan<- struct{}, outputFh *os.File, inputCh <-chan []byte) {
	const (
		errWriter = "запись данных в исходящий поток прервана ошибкой: %s"
		errClose  = "закрытие потока записи данных прервана ошибкой: %s"
	)
	var (
		err  error
		buf  []byte
		n, k int
		j    int
		tmp  []byte
	)

	// Сигнал о гарантированном запуске горутины.
	chanSendSignal(onBegCh)
	// Запись в поток данных полученных из канала, до закрытия канала.
	for buf = range inputCh {
		j, tmp = run.bytesCopySlice(buf)
		for n = 0; len(tmp[n:j]) > 0; {
			if k, err = outputFh.Write(tmp[n:j]); err != nil {
				run.debug(errWriter, err)
				break
			}
			n += k
		}
	}
	// Закрытие потока и сигнал о завершении горутины.
	if err = outputFh.Close(); err != nil {
		run.debug(errClose, err)
	}
	chanSendSignal(onEndCh)
}

// goProcessWait Ожидание завершения запущенного процесса и закрытие всех каналов и потоков данных.
func (run *impl) goProcessWait(onBegCh chan<- struct{}, cancelFn context.CancelFunc) {
	const (
		msgPidBeg    = "процесс PID: %d запущен"
		msgPidEnd    = "процесс PID: %d завершён"
		msgCloseChan = "закрытие каналов обмена данными"
		msgCloseOut  = "закрыт внешний канал STDOUT"
		msgCloseErr  = "закрыт внешний канал STDERR"
		msgStopBeg   = "завершение вспомогательных горутин, начато"
		msgStopEnd   = "завершение вспомогательных горутин, окончено"
		errCloseInp  = "закрытие трубы STDIN прервано ошибкой: %s"
		errCloseOut  = "закрытие трубы STDOUT прервано ошибкой: %s"
		errCloseErr  = "закрытие трубы STDERR прервано ошибкой: %s"
	)
	var (
		err    error
		proc   *os.Process
		status *os.ProcessState
	)

	// Сигнал о гарантированном запуске горутины.
	chanSendSignal(onBegCh)
	run.processSync.Lock()
	proc = run.process.Load()
	run.debug(msgPidBeg, proc.Pid)
	// Ожидание завершения запущенного процесса.
	status, err = proc.Wait()
	run.errSync.Lock()
	run.processStatus = status
	if run.err == nil && err != nil {
		run.err = err
	}
	run.errSync.Unlock()
	run.debug(msgPidEnd, proc.Pid)
	run.process.Store(nil)
	// Закрытие записывающих концов труб, это вызовет завершение чтения данных вспомогательными
	// горутинами после полного получения данных из труб.
	run.debug(msgCloseChan)
	if err = run.pipeOutWriter.Close(); err != nil { // STDOUT
		run.debug(errCloseOut, err)
	}
	if err = run.pipeErrWriter.Close(); err != nil { // STDERR
		run.debug(errCloseErr, err)
	} // Ожидание завершения горутин чтения данных потоков. Данные из потоков должны быть полностью
	// переданы горутине обработки данных до отправки ей сигнала завершения.
	run.debug(msgStopBeg)
	<-run.doneOut
	<-run.doneErr
	// Отправка сигнала завершения в горутину обработки данных.
	cancelFn()
	<-run.doneData
	// Закрытие канала STDIN и файлового дескриптора, это вызовет завершение горутины записи данных.
	chanClose(run.stdInpCh)
	if err = run.pipeInpReader.Close(); err != nil { // STDIN
		run.debug(errCloseInp, err)
	}
	<-run.doneInp
	// Закрытие каналов передаваемых вовне.
	if run.externalOutCh != nil {
		run.debug(msgCloseOut)
		chanClose(run.externalOutCh)
		run.externalOutCh = nil
	}
	if run.externalErrCh != nil {
		run.debug(msgCloseErr)
		chanClose(run.externalErrCh)
		run.externalErrCh = nil
	}
	run.debug(msgStopEnd)
	// Снятие блокировок.
	run.processWait.Done()
	run.processSync.Unlock()
}

// goProcessData Обработка данных:
// 1. Передача данных между буферами;
// 2. Передача данных между каналами;
// 3. Обработка события прерывания через контекст.
func (run *impl) goProcessData(onBegCh chan<- struct{}, onEndCh chan<- struct{}, ctx context.Context) {
	const (
		msgProcBeg  = "поток обмена данных запущен"
		msgProcEnd  = "поток обмена данных завершён"
		msgCancel   = "получен сигнал прерывания через контекст"
		msgToStdInp = "получен срез данных для передачи в STDIN"
		msgFrStdInp = "получены данные из канала для передачи в STDIN"
	)
	var (
		err  error
		end  bool
		ok   bool
		done <-chan struct{}
		buf  []byte
		ext  []byte
		n, k int
		j    int
		tmp  []byte
	)

	run.debug(msgProcBeg)
	buf, ext = make([]byte, run.bufLen), make([]byte, run.bufLen)
	done = ctx.Done()
	chanSendSignal(onBegCh)
	for {
		// Завершение обработки данных выполняется после полного получения данных из потоков.
		if end && run.stdOutCh == nil && run.stdErrCh == nil {
			break
		}
		select {
		// Обработка сигнала завершения обработки данных после завершения работы процесса.
		case <-done:
			run.debug(msgCancel)
			end, done = true, nil
			if run.process.Load() != nil {
				// Ошибка «process already finished» возникает при гонке завершения процесса
				// и вспомогательной горутины и не является ошибкой.
				if err = run.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
					run.errSync.Lock()
					if run.err == nil {
						run.err = err
					}
					run.errSync.Unlock()
				}
			}
		// Событие поступления новых данных в функцию STDIN.
		case <-run.onNewData:
			if end {
				continue
			}
			run.debug(msgToStdInp)
			for {
				if run.bufInp.Len() <= 0 {
					break
				}
				n, err = run.bufInp.Read(buf)
				j, tmp = run.bytesCopySlice(buf[:n])
				chanSendData(run.stdInpCh, tmp[:j])
				if err != nil {
					break
				}
			}
		// Событие поступления новых данных в канал STDOUT.
		case buf, ok = <-run.stdOutCh:
			if !ok {
				run.stdOutCh = nil
				continue
			}
			j, tmp = run.bytesCopySlice(buf)
			for n = 0; len(tmp[n:j]) > 0; {
				if k, err = run.bufOut.Write(tmp[n:j]); err != nil {
					break
				}
				if run.externalOutCh != nil {
					run.externalOutCh <- tmp[n:k]
				}
				n += k
			}
		// Событие поступления новых данных в канал STDERR.
		case buf, ok = <-run.stdErrCh:
			if !ok {
				run.stdErrCh = nil
				continue
			}
			j, tmp = run.bytesCopySlice(buf)
			for n = 0; len(tmp[n:j]) > 0; {
				if k, err = run.bufErr.Write(tmp[n:j]); err != nil {
					break
				}
				if run.externalErrCh != nil {
					run.externalErrCh <- tmp[n:k]
				}
				n += k
			}
		// Поступление новых данных для канала STDIN.
		case ext = <-run.externalInpCh:
			if end || len(ext) <= 0 {
				continue
			}
			run.debug(msgFrStdInp)
			for n = 0; len(ext[n:]) > 0; {
				j, tmp = run.bytesCopySlice(ext[n:])
				n += j
				chanSendData(run.stdInpCh, tmp[:j])
			}
		}
	}
	chanSendSignal(onEndCh)
	run.debug(msgProcEnd)
}

// chanClose Закрытие канала с защитой от паники.
func chanClose[T chan []byte | chan<- []byte | chan struct{}](c T) {
	defer func() { _ = recover() }()
	close(c)
}

// chanSendSignal Отправка сигнала в канал с защитой от паники.
func chanSendSignal(c chan<- struct{}) {
	defer func() { _ = recover() }()
	c <- struct{}{}
}

// chanSendData Отправка данных в канал с защитой от паники.
func chanSendData(c chan<- []byte, d []byte) {
	defer func() { _ = recover() }()
	c <- d
}
