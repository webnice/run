package run

import (
	"bytes"
	"strings"
	"testing"
)

// TestStdIn Проверка передачи данных в поток STDIN и получения данных из потока STDOUT.
func TestStdIn(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "StdOut(): ожидалось %q, получено: %q"
		data         = "hello\n"
	)

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "head")
	obj = New()
	obj.StdIn([]byte(data))
	// Процесс head завершается после получения указанного количества байт, не дожидаясь закрытия потока.
	if _, err = obj.RunWait(nil, "head", "-c", "6"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := string(obj.StdOut()); out != data {
		t.Errorf(tplWrongData, data, out)
	}
}

// TestStdInTwice Проверка передачи данных в поток STDIN двумя вызовами функции StdIn.
func TestStdInTwice(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "StdOut(): ожидалось %q, получено: %q"
	)

	var (
		obj  Interface
		data []byte
		err  error
	)

	commandAvailable(t, "head")
	data = []byte("hello world!")
	obj = New()
	obj.StdIn(data[:6])
	obj.StdIn(data[6:])
	if _, err = obj.RunWait(nil, "head", "-c", "12"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := string(obj.StdOut()); out != string(data) {
		t.Errorf(tplWrongData, string(data), out)
	}
}

// TestStdInCh Проверка передачи данных в поток STDIN через канал.
func TestStdInCh(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "StdOut(): ожидалось %q, получено: %q"
		data         = "hello\n"
	)

	var (
		ch  chan []byte
		obj Interface
		err error
	)

	commandAvailable(t, "head")
	ch = make(chan []byte)
	obj = New()
	obj.StdInCh(ch)
	go func() {
		ch <- []byte(data)
		close(ch)
	}()
	if _, err = obj.RunWait(nil, "head", "-c", "6"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := string(obj.StdOut()); out != data {
		t.Errorf(tplWrongData, data, out)
	}
}

// TestStdInDeadProcess Проверка передачи данных в поток STDIN мгновенно завершившегося процесса.
func TestStdInDeadProcess(t *testing.T) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var (
		obj  Interface
		err  error
		data []byte
	)

	commandAvailable(t, "true")
	data = bytes.Repeat([]byte{42}, 256*1024)
	obj = New()
	obj.StdIn(data)
	if _, err = obj.RunWait(nil, "true"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
}

// TestStdInChNil Проверка работы пакета с каналом STDIN равным nil.
func TestStdInChNil(t *testing.T) {
	const tplErrorNot = "RunWait(): ожидалась ошибка nil, получена: %v"

	var obj Interface

	commandAvailable(t, "echo")
	obj = New()
	obj.StdInCh(nil)
	if _, err := obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
}

// TestStdInChBigData Проверка передачи большого объёма данных через канал STDIN.
func TestStdInChBigData(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongSize = "StdOut(): ожидалось %d байт данных, получено: %d"
		size         = 1 << 20
	)

	var (
		ch   chan []byte
		obj  Interface
		data []byte
		err  error
	)

	commandAvailable(t, "head")
	data = bytes.Repeat([]byte{42}, size)
	ch = make(chan []byte)
	obj = New()
	obj.StdInCh(ch)
	go func() {
		ch <- data
		close(ch)
	}()
	// Процесс head завершается после получения указанного количества байт.
	if _, err = obj.RunWait(nil, "head", "-c", "1048576"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if n := len(obj.StdOut()); n != size {
		t.Errorf(tplWrongSize, size, n)
	}
}

// TestStdOutCh Проверка получения данных из потока STDOUT через канал.
func TestStdOutCh(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "STDOUT: ожидалось %q, получено: %q"
	)

	var (
		ch  <-chan []byte
		obj Interface
		buf bytes.Buffer
		err error
	)

	commandAvailable(t, "echo")
	obj = New()
	ch = obj.StdOutCh()
	if _, err = obj.RunWait(nil, "echo", "hello"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	// Чтение данных из канала до его закрытия.
	for data := range ch {
		buf.Write(data)
	}
	if out := buf.String(); out != "hello\n" {
		t.Errorf(tplWrongData, "hello\n", out)
	}
}

// TestStdErr Проверка получения данных из потока STDERR.
func TestStdErr(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "StdErr(): ожидался текст %q, получено: %q"
	)

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "sh")
	obj = New()
	if _, err = obj.RunWait(nil, "sh", "-c", "echo errtext >&2"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := string(obj.StdErr()); !strings.Contains(out, "errtext") {
		t.Errorf(tplWrongData, "errtext", out)
	}
}

// TestStdErrCh Проверка получения данных из потока STDERR через канал.
func TestStdErrCh(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "STDERR: ожидался текст %q, получено: %q"
	)

	var (
		ch  <-chan []byte
		obj Interface
		buf bytes.Buffer
		err error
	)

	commandAvailable(t, "sh")
	obj = New()
	ch = obj.StdErrCh()
	if _, err = obj.RunWait(nil, "sh", "-c", "echo errtext >&2"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	// Чтение данных из канала до его закрытия.
	for data := range ch {
		buf.Write(data)
	}
	if out := buf.String(); !strings.Contains(out, "errtext") {
		t.Errorf(tplWrongData, "errtext", out)
	}
}
