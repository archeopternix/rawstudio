package main

import (
	"context"
	"log"
)

func (s *shell) post(ctx context.Context, fn func()) {
	if err := s.app.Post(ctx, fn); err != nil && ctx.Err() == nil {
		log.Printf("[ERROR] UI callback: %v", err)
	}
}
func (s *shell) showError(title string, err error) {
	if err != nil {
		log.Printf("[ERROR] %s: %v", title, err)
		s.app.ShowError(title, err)
	}
}
func (s *shell) processingError(err error) {
	log.Printf("[ERROR] Processing: %v", err)
	s.message.Set(err.Error())
}
func (s *shell) warning(msg string) {
	log.Printf("[WARN] %s", msg)
	s.message.Set(msg)
}
