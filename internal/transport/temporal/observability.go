package temporal

import (
	"context"
	"log/slog"

	"github.com/go-kratos/kratos-layout/internal/observability"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/interceptor"
)

type activityObservability struct {
	interceptor.WorkerInterceptorBase
}

func (*activityObservability) InterceptActivity(_ context.Context, next interceptor.ActivityInboundInterceptor) interceptor.ActivityInboundInterceptor {
	return &activityObservabilityInbound{interceptor.ActivityInboundInterceptorBase{Next: next}}
}

type activityObservabilityInbound struct {
	interceptor.ActivityInboundInterceptorBase
}

func (i *activityObservabilityInbound) ExecuteActivity(ctx context.Context, in *interceptor.ExecuteActivityInput) (any, error) {
	finish := observability.StartOperation(ctx, slog.Default(), "temporal")
	success := false
	defer func() { finish(success) }()
	result, err := i.Next.ExecuteActivity(ctx, in)
	success = err == nil || err == activity.ErrResultPending
	return result, err
}
