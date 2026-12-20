# Reject control characters in order line SKUs

SKUs appear on packing slips as single-line text. When an order is placed,
every line's SKU must reject Unicode control characters, including tabs and
newlines. Callers that use `OrderUsecase.Create` directly must get the same
result as API callers. Return the existing typed invalid-argument error
before any repository write or event.

Keep the other order validation and keep valid SKU text unchanged. The rule
applies only to placing an order: an existing order whose line has a control
character in its SKU must still move through its lifecycle, for example a
customer cancellation. Keep the existing protobuf, persistence, and event
contracts.
