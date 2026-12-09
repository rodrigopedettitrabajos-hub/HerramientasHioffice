package main

import (
	_ "embed"
	"runtime"

	"fyne.io/systray"
)

//go:embed icono.ico
var iconoICO []byte

const hayBandeja = true

// Ícono junto al reloj de Windows: al cerrar la página el programa sigue en segundo plano.
func startTray(addr string) {
	go func() {
		runtime.LockOSThread() // la ventana del ícono y su bucle de mensajes van en el mismo hilo
		systray.Run(func() {
			systray.SetIcon(iconoICO)
			systray.SetTooltip("Herramientas HiOffice")
			systray.SetOnTapped(func() { openBrowser(addr) })
			abrir := systray.AddMenuItem("Abrir Herramientas HiOffice", "")
			systray.AddSeparator()
			cerrar := systray.AddMenuItem("Cerrar del todo", "")
			for {
				select {
				case <-abrir.ClickedCh:
					openBrowser(addr)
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
