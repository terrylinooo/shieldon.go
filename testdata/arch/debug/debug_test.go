package debug

import "fmt"

func helper() { fmt.Println("tests may print"); panic("tests may panic") }
