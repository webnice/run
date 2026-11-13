package run

// StdInCh Канал с данными для потока STDIN. Канал должен быть закрыт там же где открывался.
// Функция читает канал и передаёт процессу данные, до тех пор пока канал открыт и процесс запущен.
func (run *impl) StdInCh(ch <-chan []byte) (ret Interface) {
	ret = run
	run.externalInpCh = ch

	return
}

// StdIn Данные, отправляемые процессу в поток STDIN после запуска процесса.
func (run *impl) StdIn(buf []byte) (ret Interface) {
	const errTpl = "запись среза байт в буфер STDIN прервана ошибкой: %s"

	ret = run
	if _, err := run.bufInp.Write(buf); err != nil {
		run.debug(errTpl, err)
	}
	chanSendSignal(run.onNewData)

	return
}

// StdOutCh Канал с данными полученными из процесса через поток STDOUT. Канал будет закрыт после завершения
// процесса. Канал не создаётся, если функция не вызывалась.
func (run *impl) StdOutCh() (ret <-chan []byte) {
	const msgStdOut = "открыт внешний канал STDOUT"

	run.debug(msgStdOut)
	run.externalOutCh = make(chan []byte, run.chanLen)
	ret = run.externalOutCh

	return
}

// StdOut Данные, полученные от процесса через поток STDOUT.
func (run *impl) StdOut() (ret []byte) {
	ret = run.bufOut.Bytes()

	return
}

// StdErrCh Канал с данными полученными из процесса через поток STDERR. Канал будет закрыт после завершения
// процесса. Канал не создаётся, если функция не вызывалась.
func (run *impl) StdErrCh() (ret <-chan []byte) {
	const msgStdErr = "открыт внешний канал STDERR"

	run.debug(msgStdErr)
	run.externalErrCh = make(chan []byte, run.chanLen)
	ret = run.externalErrCh

	return
}

// StdErr Данные, полученные от процесса через поток STDERR.
func (run *impl) StdErr() (ret []byte) {
	ret = run.bufErr.Bytes()

	return
}
