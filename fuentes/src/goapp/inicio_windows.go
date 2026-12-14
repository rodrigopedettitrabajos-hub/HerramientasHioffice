//go:build windows

package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// «Iniciar con Windows»: una entrada en HKCU\...\Run (no pide permisos de administrador).
const runKey, runNombre = `Software\Microsoft\Windows\CurrentVersion\Run`, "Herramientas HiOffice"

const inicioSoportado = true

func inicioActivo() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runNombre)
	return err == nil
}

// La actualización deja el exe nuevo en la misma ruta, así que la entrada sigue valiendo.
func setInicio(activo bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !activo {
		if err := k.DeleteValue(runNombre); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	if exePath == "" {
		return errors.New("no sé dónde está el programa")
	}
	return k.SetStringValue(runNombre, `"`+exePath+`" --inicio`)
}
