# Translate order storage constraint errors

A deployment may add its own uniqueness constraint on the `orders` table, for
example one order per customer during a launch sale. When the order row
insert fails with a storage constraint violation, `OrderRepo.CreateOrder` must
return an error matching `biz.ErrOrderInvalidArgument` through `errors.Is`.
Keep the driver and the persistence record inside the storage adapter. Keep
`NewOrderRepo` returning the `biz.OrderRepo` interface.

Keep the existing behavior for missing rows and unrelated failures. Preserve
the transaction that writes the order and its lines: a failed write must
leave the stored orders and order lines unchanged. The database constraint is
part of this scenario's deployment and requires no schema change in the
template.
