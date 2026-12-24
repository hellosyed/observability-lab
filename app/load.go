package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

var (
	products = []string{
		"axe", "backpack", "blanket", "boots", "bottle", "bowl", "cap", "chair", "compass", "cooler", "cup", "filter",
		"flask", "gloves", "hammock", "headlamp", "hook", "jacket", "kettle", "knife", "lantern", "map", "mat", "mug",
		"pan", "pole", "poncho", "rope", "socks", "spoon", "stove", "tarp", "tent", "torch", "towel", "whistle",
	}
	cards = []string{"visa", "mastercard", "amex"}
)

// randomCart has 10 to 14 different products, so about one in three has a tent.
func randomCart() cart {
	items := make([]string, 0, 14)
	for _, i := range rand.Perm(len(products))[:10+rand.IntN(5)] {
		items = append(items, products[i])
	}
	return cart{Items: items, Card: cards[rand.IntN(len(cards))]}
}

// load sends CHECKOUTS_PER_SECOND until ctx ends. It sends no telemetry.
func load(ctx context.Context, shopURL string) error {
	rate, err := strconv.ParseFloat(env("CHECKOUTS_PER_SECOND", "5"), 64)
	if err != nil || rate <= 0 || rate > 100 {
		return errors.New("CHECKOUTS_PER_SECOND must be more than 0 and at most 100")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	tick := time.NewTicker(time.Duration(float64(time.Second) / rate))
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			go func() {
				if err := send(ctx, client, shopURL); err != nil && ctx.Err() == nil {
					slog.Warn("checkout not sent", "error", err)
				}
			}()
		}
	}
}

func send(ctx context.Context, client *http.Client, shopURL string) error {
	body, err := json.Marshal(randomCart())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, shopURL+"/checkout", bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	_, err = io.Copy(io.Discard, res.Body)
	return err
}
