// Windows 10/11 bildirimi (WinRT). Simge balonundan farkı: her bildirim kendi adresini taşır ve
// bildirim merkezinde sonradan tıklanınca da çalışır (bafymonitor:<numara> protokolü).
// Açılamazsa tray_windows.go eski balona döner.
package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	toastApp    = "BAFY.WatchMonitor"
	toastScheme = "bafymonitor"
)

var (
	combase      = windows.NewLazySystemDLL("combase.dll")
	roInit       = combase.NewProc("RoInitialize")
	roUninit     = combase.NewProc("RoUninitialize")
	roActivate   = combase.NewProc("RoActivateInstance")
	roFactory    = combase.NewProc("RoGetActivationFactory")
	newHString   = combase.NewProc("WindowsCreateString")
	freeHString  = combase.NewProc("WindowsDeleteString")
	iidXmlIO     = windows.GUID{Data1: 0x6cd0e74e, Data2: 0xee65, Data3: 0x4489, Data4: [8]byte{0x9e, 0xbf, 0xca, 0x43, 0xe8, 0x7b, 0xa6, 0x37}}
	iidXmlDoc    = windows.GUID{Data1: 0xf7f3a506, Data2: 0x1e87, Data3: 0x42d6, Data4: [8]byte{0xbc, 0xfb, 0xb8, 0xc8, 0x09, 0xfa, 0x54, 0x94}}
	iidFactory   = windows.GUID{Data1: 0x04124b20, Data2: 0x82c6, Data3: 0x4229, Data4: [8]byte{0xb1, 0x09, 0xfd, 0x9e, 0xd4, 0x66, 0x2b, 0x53}}
	iidNotifiers = windows.GUID{Data1: 0x50ac103f, Data2: 0xd235, Data3: 0x4598, Data4: [8]byte{0xbb, 0xef, 0x98, 0xfe, 0x4d, 0x1a, 0x3a, 0xd4}}
)

// registerToast bildirimin adını, simgesini ve tıklanınca çalışacak dosyayı bu kullanıcıya yazar.
func registerToast(exe, icon string) error {
	set := func(path string, values map[string]string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		for name, v := range values {
			if err := k.SetStringValue(name, v); err != nil {
				return err
			}
		}
		return nil
	}
	app := map[string]string{"DisplayName": "BAFY Watch Monitor"}
	if icon != "" {
		app["IconUri"] = icon
	}
	if err := set(`Software\Classes\AppUserModelId\`+toastApp, app); err != nil {
		return err
	}
	if err := set(`Software\Classes\`+toastScheme, map[string]string{"": "URL:BAFY Watch Monitor", "URL Protocol": ""}); err != nil {
		return err
	}
	return set(`Software\Classes\`+toastScheme+`\shell\open\command`, map[string]string{"": `"` + exe + `" "%1"`})
}

func unregisterToast() {
	for _, p := range []string{`\shell\open\command`, `\shell\open`, `\shell`, ""} {
		registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+toastScheme+p)
	}
	registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+toastApp)
}

func toastXML(title, text string, id int64, image string) string {
	esc := func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	pic := ""
	if image != "" {
		pic = `<image placement="appLogoOverride" src="` + esc(image) + `"/>`
	}
	// Ses programın kendi çanıdır; Windows'unki susturulur.
	return `<toast activationType="protocol" launch="` + toastScheme + ":" + strconv.FormatInt(id, 10) + `"><visual><binding template="ToastGeneric"><text>` +
		esc(title) + `</text><text>` + esc(text) + `</text>` + pic + `</binding></visual><audio silent="true"/></toast>`
}

// comCall nesnenin sıradaki yöntemini çağırır.
func comCall(obj unsafe.Pointer, method int, args ...uintptr) error {
	vtbl := *(**[16]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vtbl[method], append([]uintptr{uintptr(obj)}, args...)...)
	return hresult(r)
}

func hresult(r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("Windows bildirimi: 0x%08x", uint32(r))
	}
	return nil
}

func hstring(s string) (uintptr, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	r, _, _ := newHString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, hresult(r)
}

// showToast kendi iş parçacığında çalışır; çağıranın COM durumuna dokunmaz.
func showToast(doc string) error {
	if err := combase.Load(); err != nil {
		return err
	}
	done := make(chan error)
	go func() {
		runtime.LockOSThread() // bırakılmaz: iş parçacığı işlevle birlikte kapanır
		done <- toastOnThread(doc)
	}()
	return <-done
}

func toastOnThread(doc string) error {
	r, _, _ := roInit.Call(1)
	if err := hresult(r); err != nil {
		return err
	}
	defer roUninit.Call()
	var held []unsafe.Pointer
	var strs []uintptr
	defer func() {
		for i := len(held) - 1; i >= 0; i-- {
			comCall(held[i], 2) // Release
		}
		for _, s := range strs {
			freeHString.Call(s)
		}
	}()
	str := func(s string) (uintptr, error) {
		h, err := hstring(s)
		if err == nil {
			strs = append(strs, h)
		}
		return h, err
	}
	keep := func(p unsafe.Pointer) unsafe.Pointer { held = append(held, p); return p }
	query := func(obj unsafe.Pointer, iid *windows.GUID) (unsafe.Pointer, error) {
		var out unsafe.Pointer
		if err := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); err != nil {
			return nil, err
		}
		return keep(out), nil
	}
	factory := func(class string, iid *windows.GUID) (unsafe.Pointer, error) {
		name, err := str(class)
		if err != nil {
			return nil, err
		}
		var out unsafe.Pointer
		r, _, _ := roFactory.Call(name, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
		if err := hresult(r); err != nil {
			return nil, err
		}
		return keep(out), nil
	}

	class, err := str("Windows.Data.Xml.Dom.XmlDocument")
	if err != nil {
		return err
	}
	var raw unsafe.Pointer
	r, _, _ = roActivate.Call(class, uintptr(unsafe.Pointer(&raw)))
	if err := hresult(r); err != nil {
		return err
	}
	keep(raw)
	io, err := query(raw, &iidXmlIO)
	if err != nil {
		return err
	}
	text, err := str(doc)
	if err != nil {
		return err
	}
	if err := comCall(io, 6, text); err != nil { // LoadXml
		return err
	}
	xdoc, err := query(raw, &iidXmlDoc)
	if err != nil {
		return err
	}
	maker, err := factory("Windows.UI.Notifications.ToastNotification", &iidFactory)
	if err != nil {
		return err
	}
	var toast unsafe.Pointer
	if err := comCall(maker, 6, uintptr(xdoc), uintptr(unsafe.Pointer(&toast))); err != nil { // CreateToastNotification
		return err
	}
	keep(toast)
	manager, err := factory("Windows.UI.Notifications.ToastNotificationManager", &iidNotifiers)
	if err != nil {
		return err
	}
	app, err := str(toastApp)
	if err != nil {
		return err
	}
	var notifier unsafe.Pointer
	if err := comCall(manager, 7, app, uintptr(unsafe.Pointer(&notifier))); err != nil { // CreateToastNotifierWithId
		return err
	}
	keep(notifier)
	return comCall(notifier, 6, uintptr(toast)) // Show
}
