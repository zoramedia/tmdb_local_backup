package main

import (
	"fmt"
	"os"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/license"
)

func main() {
	date := ""
	if len(os.Args) > 1 {
		date = os.Args[1]
	}
	if date == "" {
		date = time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	}
	fmt.Print(license.PrintGenerate(date))
}
