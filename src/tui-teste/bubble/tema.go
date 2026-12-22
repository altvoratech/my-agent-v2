package main

import "charm.land/lipgloss/v2"

// Cores e medidas da tela. Um componente novo usa estas, em vez de criar as suas.
func ink(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	dim    = ink("#7a7f94")
	faded  = ink("#4a4e5e")
	accent = ink("#fbbf24")
	green  = ink("#86efac")
	red    = ink("#f87171")
	blue   = ink("#7dd3fc")
	violet = ink("#c4b5fd")
	orange = ink("#fdba74")
	white  = ink("#d5d9e6")

	field = lipgloss.Color("#212228") // fundo do campo de texto
	keyBG = lipgloss.Color("#2f3340") // fundo das teclas

	user = lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).BorderForeground(blue.GetForeground()).Background(lipgloss.Color("#18191e")).Padding(1)
	card = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent.GetForeground()).Padding(0, 1)
)

const (
	pickerLimit = 64  // largura máxima dos seletores
	windowLimit = 100 // e das janelas com texto ou código
	roomy       = 20  // com esta altura há linhas em branco entre as partes
	airy        = 24  // e com esta, também em volta da dica
)
