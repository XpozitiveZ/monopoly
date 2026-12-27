//go:build demo

package game

import "math/rand/v2"

// Seeded dice and card draws for reproducible local demonstrations.
func (g *State) DemoSeed(seed uint64) {
	g.draw = rand.New(rand.NewPCG(seed, 73)).IntN
}
