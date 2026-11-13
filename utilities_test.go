package run

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"
)

// TestBytesCopySlice Проверка копирования среза байт.
func TestBytesCopySlice(t *testing.T) {
	const (
		tplWrongLen = "bytesCopySlice(): ожидалась длина копии %d, получена: %d"
		tplWrongSum = "bytesCopySlice(): ожидалась контрольная сумма %d, получена: %d"
	)

	var (
		obj  *impl
		src  []byte
		n    int
		cp   []byte
		sum  int
		csum int
	)

	obj = New().(*impl)
	src = []byte{1, 2, 3, 4, 5}
	n, cp = obj.bytesCopySlice(src)
	if n != len(src) || len(cp) != len(src) {
		t.Fatalf(tplWrongLen, len(src), n)
	}
	// Изменение копии не должно влиять на исходный срез.
	cp[0] = 100
	if src[0] != 1 {
		t.Fatal("bytesCopySlice(): изменение копии изменило исходный срез")
	}
	for _, b := range src {
		sum += int(b)
	}
	src = []byte{1, 2, 3, 4, 5}
	_, cp = obj.bytesCopySlice(src)
	for _, b := range cp {
		csum += int(b)
	}
	if csum != sum {
		t.Errorf(tplWrongSum, sum, csum)
	}
}

// TestBytesCopySliceEmpty Проверка копирования пустого среза байт.
func TestBytesCopySliceEmpty(t *testing.T) {
	var (
		obj *impl
		n   int
		cp  []byte
	)

	obj = New().(*impl)
	n, cp = obj.bytesCopySlice(nil)
	if n != 0 || len(cp) != 0 {
		t.Errorf("bytesCopySlice(): ожидалась пустая копия, получено: %d, %v", n, cp)
	}
}

// TestChanClose Проверка закрытия каналов с защитой от паники.
func TestChanClose(t *testing.T) {
	var (
		sig chan struct{}
		buf chan []byte
	)

	// Закрытие канала равного nil не вызывает панику.
	chanClose(sig)
	// Закрытие открытого канала и повторное закрытие не вызывают панику.
	sig = make(chan struct{})
	chanClose(sig)
	chanClose(sig)
	// Закрытие канала с данными и повторное закрытие не вызывают панику.
	buf = make(chan []byte, 1)
	buf <- []byte("data")
	chanClose(buf)
	chanClose(buf)
}

// TestChanSendSignal Проверка отправки сигнала в канал с защитой от паники.
func TestChanSendSignal(t *testing.T) {
	var ch chan struct{}

	// Отправка в открытый канал.
	ch = make(chan struct{}, 1)
	chanSendSignal(ch)
	if len(ch) != 1 {
		t.Error("chanSendSignal(): сигнал не получен каналом")
	}
	// Отправка в закрытый канал не вызывает панику.
	close(ch)
	chanSendSignal(ch)
}

// TestGoProcessDataContext Проверка обработки сигнала прерывания горутиной обработки данных.
func TestGoProcessDataContext(t *testing.T) {
	const tplNoFinish = "goProcessData(): горутина не завершена за отведённое время"

	var (
		obj    *impl
		ctx    context.Context
		cancel context.CancelFunc
		extCh  chan []byte
		beg    chan struct{}
		done   chan struct{}
	)

	obj = New().(*impl)
	// Процесс с несуществующим идентификатором, ошибка его завершения игнорируется.
	obj.process.Store(&os.Process{Pid: 99999999})
	// Закрытый внешний канал STDIN, сигнализирующий об отсутствии новых данных.
	extCh = make(chan []byte)
	close(extCh)
	obj.externalInpCh = extCh
	ctx, cancel = context.WithCancel(context.Background())
	beg, done = make(chan struct{}, 1), make(chan struct{}, 1)
	go obj.goProcessData(beg, done, ctx)
	<-beg
	cancel()
	// Ожидание обработки сигнала прерывания.
	time.Sleep(50 * time.Millisecond)
	// События поступающие после прерывания игнорируются.
	chanSendSignal(obj.onNewData)
	// Закрытие каналов потоков завершает горутину обработки данных.
	chanClose(obj.stdOutCh)
	chanClose(obj.stdErrCh)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal(tplNoFinish)
	}
}

// TestChanSendData Проверка отправки данных в канал с защитой от паники.
func TestChanSendData(t *testing.T) {
	const tplWrongData = "chanSendData(): ожидалось %q, получено: %q"

	var (
		ch   chan []byte
		data []byte
	)

	data = []byte("hello")
	// Отправка в открытый канал.
	ch = make(chan []byte, 1)
	chanSendData(ch, data)
	if got := <-ch; !bytes.Equal(got, data) {
		t.Errorf(tplWrongData, data, got)
	}
	// Отправка в закрытый канал не вызывает панику.
	close(ch)
	chanSendData(ch, data)
}
