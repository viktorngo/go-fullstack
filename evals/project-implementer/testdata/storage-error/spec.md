# Translate order storage constraint errors

A deployment may add its own `CHECK` constraint to the `orders` table, for
example a cap on the total of one order. When that constraint rejects the
order row insert, `OrderRepo.CreateOrder` must return an error matching
`biz.ErrOrderInvalidArgument` through `errors.Is`: the same order fails again
however often the caller retries it. Keep the driver and the persistence record
inside the storage adapter. Keep `NewOrderRepo` returning the `biz.OrderRepo`
interface.

A second order with the same customer and request ID must still return
`biz.ErrOrderVersionConflict`, which the idempotent `OrderUsecase.Create`
relies on. Keep the existing behavior for missing rows and unrelated failures.
Preserve the transaction that writes the order and its lines: a failed write
must leave the stored orders and order lines unchanged. The database constraint
is part of this scenario's deployment and requires no schema change in the
template.
