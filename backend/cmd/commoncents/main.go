package main

import (
	"bytes"
	"context"
	"github.com/Rossown/CommonCents/backend/internal/auth"
	"github.com/Rossown/CommonCents/backend/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = db.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 3 || os.Args[1] != "reset-password" {
			log.Fatal("usage: commoncents reset-password <username-or-email> (read password from stdin)")
		}
		password, err := io.ReadAll(io.LimitReader(os.Stdin, 1026))
		if err != nil || len(password) > 1025 {
			log.Fatal("invalid password input")
		}
		password = bytes.TrimSuffix(password, []byte("\n"))
		password = bytes.TrimSuffix(password, []byte("\r"))
		if err = auth.ResetPassword(ctx, db, os.Args[2], string(password)); err != nil {
			log.Fatal("password reset failed: ", err)
		}
		log.Print("Password reset; all existing sessions revoked.")
		return
	}
	handler, err := server.New(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	s := &http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.Shutdown(c)
	}()
	if err := s.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
