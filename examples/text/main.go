package main

import (
	"fmt"
	"log"
	"time"

	"github.com/softovick/printwire-go/mxw01"
)

func main() {
	p, err := mxw01.Open("", 20*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	st, err := p.Status()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("state=%s supply=%d%% temp=%dC paper=%v\n",
		st.State, st.Supply, st.Temperature, st.Paper)
	if err := st.Err(); err != nil {
		log.Fatal(err)
	}

	job := mxw01.DefaultJob(mxw01.Roll58)
	err = p.PrintText("Hello from Go!\nПривет, MXW01!",
		mxw01.TextOptions{SizePt: 14, Align: mxw01.AlignCenter}, job)
	if err != nil {
		log.Fatal(err)
	}
}
