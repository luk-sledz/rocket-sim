// Package control zawiera bezstanowe regulatory lotu: wysokość, ruch boczny,
// postawę oraz rampę kąta w manewrze flip.
//
// Stan (całka boczna, faza lotu) przechowuje wywołujący — zwykle Session
// w internal/server. Opis równań i strojenia: docs/control/.
package control
