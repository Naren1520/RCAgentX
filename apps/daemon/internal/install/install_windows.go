//go:build windows

package install

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	exeName      = AppName + ".exe"
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + AppName
)

// root is %LOCALAPPDATA%\Programs: where Windows expects per-user apps.
func root() (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return "", errors.New("LOCALAPPDATA is not set, so there is nowhere to install to")
	}
	return filepath.Join(local, "Programs", AppName), nil
}

// Location is where the program is, or would be, installed.
func Location() string {
	dir, err := root()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, exeName)
}

func samePath(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// Needed reports whether this copy is running from somewhere other than the
// install location, such as the Downloads folder.
func Needed() bool {
	self, err := os.Executable()
	target := Location()
	return err == nil && target != "" && !samePath(self, target)
}

func shortcutPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "", errors.New("APPDATA is not set")
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", AppName+".lnk"), nil
}

// Install copies this program to the install location and registers it with
// Windows. If an older copy is running it is stopped first. It returns the
// path of the installed program.
func Install(version string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find this program's own file: %w", err)
	}
	dir, err := root()
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, exeName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}

	stopRunning(target)
	if err := copyFile(self, target); err != nil {
		return "", fmt.Errorf("copy the program to %s: %w", dir, err)
	}
	// Problems below leave a working install, so they are logged, not fatal.
	if err := createShortcut(target); err != nil {
		slog.Warn("could not create the Start menu shortcut", "err", err)
	}
	if err := registerUninstall(target, dir, version); err != nil {
		slog.Warn("could not add the entry to Installed apps", "err", err)
	}
	return target, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	// A program that is still exiting keeps its file locked for a moment.
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmp, to)
		if err == nil || attempt >= 20 {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// stopRunning ends other running copies of the program at path, and the
// helper processes they started, so their files can be replaced or deleted.
func stopRunning(path string) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snapshot)
	self := uint32(os.Getpid())

	children := map[uint32][]uint32{}
	var candidates []uint32
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		if entry.ProcessID != self && strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), exeName) {
			candidates = append(candidates, entry.ProcessID)
		}
	}

	for _, pid := range candidates {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		size := uint32(len(buf))
		match := windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil && samePath(windows.UTF16ToString(buf[:size]), path)
		if match {
			terminate(h)
		}
		windows.CloseHandle(h)
		if !match {
			continue
		}
		// The window's helper processes outlive it for a while and keep its
		// data files open, so end them as well.
		for queue := children[pid]; len(queue) > 0; queue = queue[1:] {
			child := queue[0]
			if child == self {
				continue
			}
			queue = append(queue, children[child]...)
			if ch, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, child); err == nil {
				terminate(ch)
				windows.CloseHandle(ch)
			}
		}
	}
}

func terminate(h windows.Handle) {
	if windows.TerminateProcess(h, 0) == nil {
		_, _ = windows.WaitForSingleObject(h, 5000)
	}
}

func createShortcut(target string) error {
	link, err := shortcutPath()
	if err != nil {
		return err
	}
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oleErr *ole.OleError
		// S_FALSE (1) means COM was already set up on this thread, which is fine.
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 {
			return err
		}
	}
	defer ole.CoUninitialize()

	shell, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer shell.Release()
	dispatch, err := shell.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer dispatch.Release()
	created, err := oleutil.CallMethod(dispatch, "CreateShortcut", link)
	if err != nil {
		return err
	}
	shortcut := created.ToIDispatch()
	defer shortcut.Release()
	for name, value := range map[string]string{
		"TargetPath":       target,
		"WorkingDirectory": filepath.Dir(target),
		"Description":      "Reach this laptop's coding agents from your phone",
	} {
		if _, err := oleutil.PutProperty(shortcut, name, value); err != nil {
			return err
		}
	}
	_, err = oleutil.CallMethod(shortcut, "Save")
	return err
}

func registerUninstall(target, dir, version string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range map[string]string{
		"DisplayName":          AppName,
		"DisplayVersion":       version,
		"Publisher":            Publisher,
		"InstallLocation":      dir,
		"DisplayIcon":          target,
		"UninstallString":      fmt.Sprintf(`"%s" %s`, target, UninstallFlag),
		"QuietUninstallString": fmt.Sprintf(`"%s" %s %s`, target, UninstallFlag, QuietFlag),
	} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	size := uint32(0)
	if info, err := os.Stat(target); err == nil {
		size = uint32(info.Size() / 1024)
	}
	for name, value := range map[string]uint32{"NoModify": 1, "NoRepair": 1, "EstimatedSize": size} {
		if err := k.SetDWordValue(name, value); err != nil {
			return err
		}
	}
	return nil
}

// StopInstalled ends a running installed copy, so the files it holds open can
// be removed.
func StopInstalled() {
	if target := Location(); target != "" {
		stopRunning(target)
	}
}

// Uninstall removes what Install created. The program's own file cannot be
// deleted while it runs, so a hidden command deletes the folder a moment
// after this process exits. The caller removes the user's data and exits.
func Uninstall() error {
	dir, err := root()
	if err != nil {
		return err
	}
	stopRunning(filepath.Join(dir, exeName))
	if link, err := shortcutPath(); err == nil {
		_ = os.Remove(link)
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		slog.Warn("could not remove the entry from Installed apps", "err", err)
	}

	// Only ever delete the folder this package created.
	if !strings.EqualFold(filepath.Base(dir), AppName) || !strings.EqualFold(filepath.Base(filepath.Dir(dir)), "Programs") {
		return fmt.Errorf("refusing to delete unexpected folder %s", dir)
	}
	cmd := exec.Command("cmd.exe", "/C", "ping", "-n", "3", "127.0.0.1", ">NUL", "&", "rmdir", "/S", "/Q", dir)
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | windows.DETACHED_PROCESS}
	return cmd.Start()
}

// Relaunch starts the installed program, detached from this one.
func Relaunch(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

func messageBox(text string, flags uint32) int32 {
	title, _ := windows.UTF16PtrFromString(AppName)
	body, _ := windows.UTF16PtrFromString(text)
	ret, _ := windows.MessageBox(0, body, title, flags)
	return ret
}

// Notify shows a plain message box. It is used where there is no window, such
// as during uninstall.
func Notify(text string) { messageBox(text, windows.MB_OK|windows.MB_ICONINFORMATION) }

// Confirm asks a yes/no question, defaulting to no.
func Confirm(text string) bool {
	return messageBox(text, windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2) == 6 // IDYES
}
