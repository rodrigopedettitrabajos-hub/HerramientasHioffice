//go:build !windows

package main

import "errors"

const inicioSoportado = false

func inicioActivo() bool   { return false }
func setInicio(bool) error { return errors.New("sólo disponible en Windows") }
