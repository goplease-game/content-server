// Generates an Ed25519 key pair for game tickets.
//
// The private key goes to the content server config (game_ticket.private_key),
// the public key to the game server config (game_ticket.public_key).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"os"

	"github.com/goplease-game/content-server/app/gameticket"
)

func main() {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	private, public := gameticket.EncodeKeyPair(key)

	fmt.Println("content-server .config.yaml:")
	fmt.Println("  game_ticket:")
	fmt.Printf("    private_key: %q\n\n", private)
	fmt.Println("game-server .config.yaml:")
	fmt.Println("  game_ticket:")
	fmt.Printf("    public_key: %q\n", public)
}
