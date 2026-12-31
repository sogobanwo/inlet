// Command announce emails every business owner, for example before Stellar
// resets its test network. It only says what it would do unless -send is given.
//
//	announce -subject "Testnet resets on March 18" -file message.txt [-send]
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"

	_ "github.com/lib/pq"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "announce:", err)
		os.Exit(1)
	}
}

func run() error {
	subject := flag.String("subject", "", "the email's subject")
	file := flag.String("file", "", "a text file, with a blank line between paragraphs")
	send := flag.Bool("send", false, "really send it")
	flag.Parse()
	if *subject == "" || *file == "" || flag.NArg() > 0 {
		flag.Usage()
		return fmt.Errorf("-subject and -file are required")
	}
	text, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	paragraphs := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")), "\n\n")

	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	n, err := repo.NewPostgres(db).Announce(context.Background(), *send, func(to string) usecase.Email {
		return usecase.Emails{}.Announcement(to, *subject, paragraphs)
	})
	if err != nil {
		return err
	}
	if !*send {
		fmt.Printf("%d owners would get this. Add -send to send it.\n", n)
		return nil
	}
	fmt.Printf("Queued for %d owners. The API sends them.\n", n)
	return nil
}
