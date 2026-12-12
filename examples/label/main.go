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

	paper := mxw01.Label50x30
	opt := mxw01.TextOptions{SizePt: 12, Align: mxw01.AlignCenter}
	err = p.PrintLabels(3, mxw01.DefaultJob(paper), func(i int) (*mxw01.Bitmap, error) {
		return mxw01.RenderText(fmt.Sprintf("Label %d", i+1), opt, paper)
	})
	if err != nil {
		log.Fatal(err)
	}
}
