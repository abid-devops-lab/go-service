package orders

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

var ErrNotFound = errors.New("order not found")

// Order represents a customer order.
type Order struct {
	ID         string    `json:"id"`
	Item       string    `json:"item"`
	Quantity   int       `json:"quantity"`
	PriceCents int64     `json:"price_cents"`
	Currency   string    `json:"currency"`
	CreatedAt  time.Time `json:"created_at"`
}

// Store is a thread-safe in-memory order repository.
type Store struct {
	mu     sync.RWMutex
	orders map[string]Order
	seq    atomic.Uint64
}

// NewStore initializes an empty order store.
func NewStore() *Store {
	return &Store{
		orders: make(map[string]Order),
	}
}

// Create stores a new order and returns it with a generated ID and timestamp.
func (s *Store) Create(item string, quantity int, priceCents int64, currency string) Order {
	id := fmt.Sprintf("ord-%06d", s.seq.Add(1))
	order := Order{
		ID:         id,
		Item:       item,
		Quantity:   quantity,
		PriceCents: priceCents,
		Currency:   currency,
		CreatedAt:  time.Now().UTC(),
	}

	s.mu.Lock()
	s.orders[id] = order
	s.mu.Unlock()
	return order
}

// List returns all orders sorted deterministically by ID.
func (s *Store) List() []Order {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		result = append(result, o)
	}
	slices.SortFunc(result, func(a, b Order) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return result
}

// Get retrieves a single order by ID.
func (s *Store) Get(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

// Delete removes an order by ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.orders[id]; !ok {
		return ErrNotFound
	}
	delete(s.orders, id)
	return nil
}
