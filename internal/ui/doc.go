// Package ui is the surface of a client in a terminal. Model is a Bubble Tea
// model: it lays areas out, draws them on a canvas and turns keys and mouse
// gestures into requests. The state behind it lives in package client. The
// mouse router is logic of its own and knows no terminal.
//
// Everything drawn from a pane, its title and errors included, comes from
// programs and is untrusted: it reaches the terminal only through canvas, which
// lets no control character pass and keeps every cell at its column.
package ui
