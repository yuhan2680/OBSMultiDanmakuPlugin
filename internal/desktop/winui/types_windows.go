// Package winui contains native Win32 structures shared by the two message loops.
package winui

type Point struct{ X, Y int32 }
type Message struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          Point
	Private        uint32
}
type Class struct {
	Size, Style                   uint32
	Proc                          uintptr
	ClassExtra, WindowExtra       int32
	Instance, Icon, Cursor, Brush uintptr
	MenuName, ClassName           *uint16
	SmallIcon                     uintptr
}
