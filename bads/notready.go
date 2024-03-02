package __

type notReady struct {
	bad
}

var NotReadyBad notReady

func init() {
	NotReadyBad.name = "notReady"
	NotReadyBad.displayName = "Not Ready"
	NotReadyBad.badActor = NotReadyBad
	initBad(&NotReadyBad.bad)
}

func (nr notReady) beBad() {
	//fmt.Printf("Not ready start\n")
}

func (nr notReady) beGood() {
	//fmt.Printf("Not ready stop\n")
}
