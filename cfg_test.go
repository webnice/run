package run

import (
	"os"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestWorkingDirectory Проверка назначения рабочей директории процесса.
func TestWorkingDirectory(t *testing.T) {
	const (
		tplErrorNot     = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongDir     = "StdOut(): ожидалась директория %q, получено: %q"
		tplEvalSymlinks = "EvalSymlinks(): ожидалась ошибка nil, получена: %v"
	)

	var (
		obj    Interface
		dir    string
		expect string
		err    error
	)

	commandAvailable(t, "pwd")
	dir = t.TempDir()
	if expect, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatalf(tplEvalSymlinks, err)
	}
	obj = New()
	obj.WorkingDirectory(dir)
	if _, err = obj.RunWait(nil, "pwd"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := strings.TrimSpace(string(obj.StdOut())); out != expect {
		t.Errorf(tplWrongDir, expect, out)
	}
}

// TestEnvironment Проверка установки переменных окружения процесса.
func TestEnvironment(t *testing.T) {
	const (
		tplErrorNot  = "RunWait(): ожидалась ошибка nil, получена: %v"
		tplWrongData = "StdOut(): ожидалось %q, получено: %q"
	)

	var (
		obj Interface
		err error
	)

	commandAvailable(t, "sh")
	obj = New()
	obj.Environment("RUN_TEST_VAR=hello-xyz")
	if _, err = obj.RunWait(nil, "sh", "-c", "echo $RUN_TEST_VAR"); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if out := string(obj.StdOut()); out != "hello-xyz\n" {
		t.Errorf(tplWrongData, "hello-xyz", out)
	}
}

// TestChroot Проверка назначения директории chroot.
func TestChroot(t *testing.T) {
	const (
		tplNilSys   = "Chroot(): атрибут Sys не создан"
		tplWrongDir = "Chroot(): ожидалась директория %q, получено: %q"
		dir         = "/"
	)

	var obj *impl

	obj = New().(*impl)
	obj.Chroot(dir)
	if obj.attributes.Sys == nil {
		t.Fatal(tplNilSys)
	}
	if obj.attributes.Sys.Chroot != dir {
		t.Errorf(tplWrongDir, dir, obj.attributes.Sys.Chroot)
	}
}

// TestSudo Проверка назначения пользователя и группы процесса.
// Запуск процесса с изменёнными идентификаторами в тесте не выполняется,
// так как в ряде окружений (sandbox macOS) это запрещено политиками безопасности.
func TestSudo(t *testing.T) {
	const (
		tplNilSys  = "Sudo(): атрибут Sys не создан"
		tplNilCred = "Sudo(): атрибут Credential не создан"
	)

	var (
		obj *impl
		uid uint32
		gid uint32
	)

	uid, gid = uint32(os.Getuid()), uint32(os.Getgid())
	obj = New().(*impl)
	obj.Sudo(uid, gid, false, gid)
	if obj.attributes.Sys == nil {
		t.Fatal(tplNilSys)
	}
	if obj.attributes.Sys.Credential == nil {
		t.Fatal(tplNilCred)
	}
	if obj.attributes.Sys.Credential.Uid != uid || obj.attributes.Sys.Credential.Gid != gid {
		t.Errorf("Sudo(): ожидались uid=%d gid=%d, получено uid=%d gid=%d",
			uid, gid, obj.attributes.Sys.Credential.Uid, obj.attributes.Sys.Credential.Gid)
	}
}

// TestUserID Проверка поиска идентификатора пользователя по его названию.
func TestUserID(t *testing.T) {
	const tplErrorNot = "UserID(): ожидалась ошибка nil, получена: %v"

	var (
		obj Interface
		u   *osuser.User
		uid uint32
		err error
	)

	obj = New()
	if u, err = osuser.LookupId(strconv.Itoa(os.Getuid())); err != nil {
		t.Fatalf("LookupId(): ожидалась ошибка nil, получена: %v", err)
	}
	if uid, err = obj.UserID(u.Username); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if uid != uint32(os.Getuid()) {
		t.Errorf("UserID(): ожидался идентификатор %d, получен: %d", os.Getuid(), uid)
	}
}

// TestUserIDError Проверка ошибки поиска несуществующего пользователя.
func TestUserIDError(t *testing.T) {
	const tplNoError = "UserID(): ожидалась ошибка, получена nil"

	var err error

	if _, err = New().UserID("пользователь-которого-точно-нет-12345"); err == nil {
		t.Error(tplNoError)
	}
}

// TestGroupID Проверка поиска идентификатора группы по её названию.
func TestGroupID(t *testing.T) {
	const tplErrorNot = "GroupID(): ожидалась ошибка nil, получена: %v"

	var (
		obj *impl
		g   *osuser.Group
		gid uint32
		err error
	)

	obj = New().(*impl)
	if g, err = osuser.LookupGroupId(strconv.Itoa(os.Getgid())); err != nil {
		t.Fatalf("LookupGroupId(): ожидалась ошибка nil, получена: %v", err)
	}
	if gid, err = obj.GroupID(g.Name); err != nil {
		t.Fatalf(tplErrorNot, err)
	}
	if gid != uint32(os.Getgid()) {
		t.Errorf("GroupID(): ожидался идентификатор %d, получен: %d", os.Getgid(), gid)
	}
}

// TestGroupIDError Проверка ошибки поиска несуществующей группы.
func TestGroupIDError(t *testing.T) {
	const tplNoError = "GroupID(): ожидалась ошибка, получена nil"

	var err error

	if _, err = New().GroupID("группа-которой-точно-нет-12345"); err == nil {
		t.Error(tplNoError)
	}
}

// TestSysProcAttrReuse Проверка переиспользования атрибутов Sys при повторных вызовах функций настройки.
func TestSysProcAttrReuse(t *testing.T) {
	const (
		tplNilSys  = "атрибут Sys не создан"
		tplNilCred = "атрибут Credential не создан"
	)

	var obj *impl

	obj = New().(*impl)
	obj.Sudo(1, 2, true)
	obj.Chroot("/tmp")
	obj.Sudo(3, 4, false, 5, 6)
	if obj.attributes.Sys == nil {
		t.Fatal(tplNilSys)
	}
	if obj.attributes.Sys.Credential == nil {
		t.Fatal(tplNilCred)
	}
	if obj.attributes.Sys.Credential.Uid != 3 || obj.attributes.Sys.Credential.Gid != 4 {
		t.Errorf("Sudo(): ожидались uid=3 gid=4, получено uid=%d gid=%d",
			obj.attributes.Sys.Credential.Uid, obj.attributes.Sys.Credential.Gid)
	}
	if len(obj.attributes.Sys.Credential.Groups) != 2 {
		t.Errorf("Sudo(): ожидалось 2 дополнительных группы, получено: %d",
			len(obj.attributes.Sys.Credential.Groups))
	}
	if obj.attributes.Sys.Chroot != "/tmp" {
		t.Errorf("Chroot(): ожидалась директория /tmp, получено: %q", obj.attributes.Sys.Chroot)
	}
}
