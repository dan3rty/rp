package model

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrProductNotFound        = errors.New("product not found")
	ErrProductNameAlreadyUsed = errors.New("product name already used")
	ErrInsufficientStock      = errors.New("insufficient stock")
)

type Product struct {
	ProductID   uuid.UUID
	Name        string
	Description *string
	Price       int64
	Quantity    int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type FindSpec struct {
	ProductID *uuid.UUID
	Name      *string
}

type ProductRepository interface {
	NextID() (uuid.UUID, error)
	Store(product Product) error
	Find(spec FindSpec) (*Product, error)
	Delete(productID uuid.UUID) error
	ReserveStock(productID uuid.UUID, quantity int) error
	ReleaseStock(productID uuid.UUID, quantity int) error
}
