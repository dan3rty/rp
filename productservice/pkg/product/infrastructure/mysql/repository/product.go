package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"gitea.xscloud.ru/xscloud/golib/pkg/infrastructure/mysql"
	"github.com/google/uuid"
	"github.com/pkg/errors"

	"productservice/pkg/product/domain/model"
	"productservice/pkg/product/infrastructure/metrics"
)

const (
	statusSuccess = "success"
	statusError   = "error"
)

func NewProductRepository(ctx context.Context, client mysql.ClientContext) model.ProductRepository {
	return &productRepository{
		ctx:    ctx,
		client: client,
	}
}

type productRepository struct {
	ctx    context.Context
	client mysql.ClientContext
}

func (p *productRepository) NextID() (uuid.UUID, error) {
	return uuid.NewV7()
}

func (p *productRepository) Store(product model.Product) (err error) {
	start := time.Now()
	defer func() {
		status := statusSuccess
		if err != nil {
			status = statusError
		}
		metrics.DatabaseDuration.WithLabelValues("store", "product", status).Observe(time.Since(start).Seconds())
	}()

	_, err = p.client.ExecContext(p.ctx,
		`
	INSERT INTO product (product_id, name, description, price, quantity, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		name=VALUES(name),
	    description=VALUES(description),
	    price=VALUES(price),
        quantity=VALUES(quantity),
	    updated_at=VALUES(updated_at)
	`,
		product.ProductID,
		product.Name,
		toSQLNull(product.Description),
		product.Price,
		product.Quantity,
		product.CreatedAt,
		product.UpdatedAt,
	)
	return errors.WithStack(err)
}

func (p *productRepository) Find(spec model.FindSpec) (_ *model.Product, err error) {
	start := time.Now()
	defer func() {
		status := statusSuccess
		if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, model.ErrProductNotFound) {
			status = statusError
		}
		metrics.DatabaseDuration.WithLabelValues("find", "product", status).Observe(time.Since(start).Seconds())
	}()

	product := struct {
		ProductID   uuid.UUID        `db:"product_id"`
		Name        string           `db:"name"`
		Description sql.Null[string] `db:"description"`
		Price       int64            `db:"price"`
		Quantity    int32            `db:"quantity"`
		CreatedAt   time.Time        `db:"created_at"`
		UpdatedAt   time.Time        `db:"updated_at"`
	}{}
	query, args := p.buildSpecArgs(spec)

	err = p.client.GetContext(
		p.ctx,
		&product,
		`SELECT product_id, name, description, price, quantity, created_at, updated_at FROM product WHERE `+query,
		args...,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.WithStack(model.ErrProductNotFound)
		}
		return nil, errors.WithStack(err)
	}

	return &model.Product{
		ProductID:   product.ProductID,
		Name:        product.Name,
		Description: fromSQLNull(product.Description),
		Price:       product.Price,
		Quantity:    product.Quantity,
		CreatedAt:   product.CreatedAt,
		UpdatedAt:   product.UpdatedAt,
	}, nil
}

func (p *productRepository) Delete(productID uuid.UUID) (err error) {
	start := time.Now()
	defer func() {
		status := statusSuccess
		if err != nil {
			status = statusError
		}
		metrics.DatabaseDuration.WithLabelValues("delete", "product", status).Observe(time.Since(start).Seconds())
	}()

	_, err = p.client.ExecContext(p.ctx, `DELETE FROM product WHERE product_id = ?`, productID)
	return errors.WithStack(err)
}

func (p *productRepository) buildSpecArgs(spec model.FindSpec) (query string, args []interface{}) {
	var parts []string
	if spec.ProductID != nil {
		parts = append(parts, "product_id = ?")
		args = append(args, *spec.ProductID)
	}
	if spec.Name != nil {
		parts = append(parts, "name = ?")
		args = append(args, *spec.Name)
	}
	return strings.Join(parts, " AND "), args
}

func fromSQLNull[T any](v sql.Null[T]) *T {
	if v.Valid {
		return &v.V
	}
	return nil
}

func toSQLNull[T any](v *T) sql.Null[T] {
	if v == nil {
		return sql.Null[T]{}
	}
	return sql.Null[T]{
		V:     *v,
		Valid: true,
	}
}

func (p *productRepository) ReserveStock(productID uuid.UUID, quantity int) (err error) {
	start := time.Now()
	defer func() {
		status := statusSuccess
		if err != nil {
			status = statusError
		}
		metrics.DatabaseDuration.WithLabelValues("reserve_stock", "product", status).Observe(time.Since(start).Seconds())
	}()

	res, err := p.client.ExecContext(p.ctx,
		`UPDATE product SET quantity = quantity - ? WHERE product_id = ? AND quantity >= ?`,
		quantity, productID, quantity)

	if err != nil {
		return errors.WithStack(err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return errors.WithStack(err)
	}

	if rows == 0 {
		return errors.WithStack(model.ErrInsufficientStock)
	}

	return nil
}

func (p *productRepository) ReleaseStock(productID uuid.UUID, quantity int) (err error) {
	start := time.Now()
	defer func() {
		status := statusSuccess
		if err != nil {
			status = statusError
		}
		metrics.DatabaseDuration.WithLabelValues("release_stock", "product", status).Observe(time.Since(start).Seconds())
	}()

	_, err = p.client.ExecContext(p.ctx,
		`UPDATE product SET quantity = quantity + ? WHERE product_id = ?`,
		quantity, productID)
	return errors.WithStack(err)
}
