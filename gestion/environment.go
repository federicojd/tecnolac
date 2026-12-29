package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var buildVersion = "desarrollo"

func environment() string {
	if mode := os.Getenv("TECNOLAC_ENV"); mode != "" {
		return mode
	}
	if os.Getenv("TECNOLAC_PUBLIC_URL") != "" {
		return "production"
	}
	return "local"
}
func environmentLabel() string {
	switch environment() {
	case "development":
		return "DESARROLLO · Datos de prueba"
	case "production":
		return "PRODUCCIÓN"
	default:
		return "Solo en esta Mac"
	}
}
func defaultDataDir() string {
	switch environment() {
	case "development":
		return "gestion/data-dev"
	case "production":
		return "/srv/tecnolac/data"
	default:
		return "gestion/data"
	}
}
func validateEnvironment(dir string) error {
	mode := environment()
	if mode == "local" {
		return nil
	}
	if mode != "development" && mode != "production" {
		return fmt.Errorf("TECNOLAC_ENV debe ser development o production")
	}
	marker, e := os.ReadFile(filepath.Join(dir, ".tecnolac-environment"))
	if e != nil || strings.TrimSpace(string(marker)) != mode {
		return fmt.Errorf("la carpeta de datos no está identificada como %s; se cancela el inicio", mode)
	}
	if mode == "development" && os.Getenv("TECNOLAC_PUBLIC_URL") != "" {
		return fmt.Errorf("desarrollo no debe usar TECNOLAC_PUBLIC_URL")
	}
	if mode == "production" {
		if len(os.Getenv("TECNOLAC_PASSWORD")) < 12 {
			return fmt.Errorf("producción requiere TECNOLAC_PASSWORD privado de al menos 12 caracteres")
		}
		public, e := url.Parse(os.Getenv("TECNOLAC_PUBLIC_URL"))
		if e != nil || public.Scheme != "https" || public.Host == "" {
			return fmt.Errorf("producción requiere TECNOLAC_PUBLIC_URL con HTTPS")
		}
		info, e := os.Stat(filepath.Join(dir, "tecnolac.db"))
		if e != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("producción requiere la base SQLite existente; no se inicializa desde datos de desarrollo")
		}
	}
	return nil
}

func loginPassword() string {
	if password := os.Getenv("TECNOLAC_PASSWORD"); password != "" {
		return password
	}
	if environment() == "production" {
		return ""
	}
	return developmentPassword
}
