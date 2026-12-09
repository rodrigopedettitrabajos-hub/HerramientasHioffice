package main

import (
	_ "embed"
	"log"
	"runtime"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

//go:embed icono.ico
var iconoICO []byte

const hayBandeja = true

var (
	trayHilo   uint32            // hilo de la ventana del ícono (para encontrarla y mostrar avisos)
	actualizar *systray.MenuItem // «Actualizar a la versión …», oculto hasta que haya una
)

// Ícono junto al reloj de Windows: al cerrar la página el programa sigue en segundo plano.
func startTray(addr string) {
	go func() {
		runtime.LockOSThread() // la ventana del ícono y su bucle de mensajes van en el mismo hilo
		trayHilo = windows.GetCurrentThreadId()
		systray.Run(func() {
			systray.SetIcon(iconoICO)
			systray.SetTooltip("Herramientas HiOffice")
			systray.SetOnTapped(func() { openBrowser(addr) })
			abrir := systray.AddMenuItem("Abrir Herramientas HiOffice", "")
			act := systray.AddMenuItem("Actualizar", "")
			act.Hide()
			systray.AddSeparator()
			cerrar := systray.AddMenuItem("Cerrar del todo", "")
			mu.Lock()
			actualizar = act
			tag := nueva.tag
			mu.Unlock()
			if tag != "" {
				act.SetTitle("Actualizar a la versión " + tag)
				act.Show()
			}
			for {
				select {
				case <-abrir.ClickedCh:
					openBrowser(addr)
				case <-act.ClickedCh:
					if err := applyRelease(); err != nil {
						log.Printf("No se pudo actualizar: %v", err)
						aviso("No se pudo actualizar", err.Error())
						continue
					}
					select {
					case restart <- struct{}{}:
					default:
					}
				case <-cerrar.ClickedCh:
					select {
					case quit <- struct{}{}:
					default:
					}
				}
			}
		}, nil)
	}()
}

func stopTray() { systray.Quit() }

// Aviso de Windows y opción en el menú del ícono cuando sale una versión nueva.
func avisarVersion(tag string) {
	mu.Lock()
	act := actualizar
	mu.Unlock()
	if act == nil {
		return // el menú todavía no está: lo muestra startTray al armarse
	}
	act.SetTitle("Actualizar a la versión " + tag)
	act.Show()
	aviso("Versión nueva de Herramientas HiOffice: "+tag, "Clic derecho en el ícono de la H roja > «Actualizar a la versión "+tag+"».")
}

var (
	shellNotifyIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	trayVentana     windows.HWND
)

// Globo de notificación sobre el ícono que creó systray (misma ventana e ID 100 que usa fyne.io/systray).
func aviso(titulo, texto string) {
	if trayVentana == 0 {
		windows.EnumWindows(windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
			var clase [64]uint16
			if tid, _ := windows.GetWindowThreadProcessId(h, nil); tid == trayHilo {
				if n, _ := windows.GetClassName(h, &clase[0], 64); windows.UTF16ToString(clase[:n]) == "SystrayClass" {
					trayVentana = h
					return 0
				}
			}
			return 1
		}), nil)
	}
	if trayVentana == 0 {
		log.Printf("Aviso sin ícono: %s", titulo)
		return
	}
	// Misma estructura que NOTIFYICONDATAW (y que la de fyne.io/systray)
	var nid struct {
		Size                       uint32
		Wnd                        windows.HWND
		ID, Flags, CallbackMessage uint32
		Icon                       windows.Handle
		Tip                        [128]uint16
		State, StateMask           uint32
		Info                       [256]uint16
		Timeout, Version           uint32
		InfoTitle                  [64]uint16
		InfoFlags                  uint32
		GuidItem                   windows.GUID
		BalloonIcon                windows.Handle
	}
	nid.Size = uint32(unsafe.Sizeof(nid))
	nid.Wnd, nid.ID = trayVentana, 100
	nid.Flags = 0x10    // NIF_INFO
	nid.InfoFlags = 0x1 // NIIF_INFO
	copy(nid.InfoTitle[:63], windows.StringToUTF16(titulo))
	copy(nid.Info[:255], windows.StringToUTF16(texto))
	shellNotifyIcon.Call(1 /* NIM_MODIFY */, uintptr(unsafe.Pointer(&nid)))
}
