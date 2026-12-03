// Command mysqlexplain interprets exported MySQL/MariaDB EXPLAIN output offline.
package main

import (
	"os"

	mysqlexplaintuning "github.com/Trysac/sk076-mysql-explain-tuning"
)

func main() {
	os.Exit(mysqlexplaintuning.Run(os.Args[1:], os.Stdout, os.Stderr, os.ReadFile))
}
