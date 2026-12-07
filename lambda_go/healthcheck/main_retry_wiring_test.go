package main

// runHealthCheck が retry.go を「実際に経由している」ことを固定する。
//
// ユーティリティを置いただけで呼び出し元に結線していない、という欠陥は
// カバレッジでは検出できない（retry_test.go だけなら 100% 近くになる）。
//
// このハンドラーで特に大事なのは「誤報を出さないこと」。
// Describe 系 API がスロットリングされただけで Healthy=false にすると、
// 実際には健全なのに異常と報告してしまう。
// 監視の仕組みが誤報を出すと、本物の異常まで信用されなくなる。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
)

// ── 実待機ゼロのリトライ設定 ──────────────────────────────────

// wiringRetrier は実待機ゼロ・ジッター無しへ差し替える。
// retrier は値型なので、復元は代入だけでよい。
func wiringRetrier(t *testing.T, maxAttempts int) {
	t.Helper()
	original := retrier
	retrier = Retrier{
		Config: RetryConfig{
			MaxAttempts: maxAttempts,
			BaseDelay:   time.Millisecond,
			MaxDelay:    time.Millisecond,
			Jitter:      false,
		},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	t.Cleanup(func() { retrier = original })
}

// ── 何回目かで応答を変えるモック ──────────────────────────────

type flakyELBV2 struct {
	calls     int
	failUntil int // この回数までは err を返す
	err       error
}

func (m *flakyELBV2) DescribeTargetHealth(
	context.Context,
	*elasticloadbalancingv2.DescribeTargetHealthInput,
	...func(*elasticloadbalancingv2.Options),
) (*elasticloadbalancingv2.DescribeTargetHealthOutput, error) {
	m.calls++
	if m.calls <= m.failUntil {
		return nil, m.err
	}
	// ターゲット 0 件＝全台 healthy 扱い（この試験の関心は回数と Healthy）
	return &elasticloadbalancingv2.DescribeTargetHealthOutput{}, nil
}

type flakyEC2 struct {
	calls     int
	failUntil int
	err       error
}

func (m *flakyEC2) DescribeInstanceStatus(
	context.Context,
	*ec2.DescribeInstanceStatusInput,
	...func(*ec2.Options),
) (*ec2.DescribeInstanceStatusOutput, error) {
	m.calls++
	if m.calls <= m.failUntil {
		return nil, m.err
	}
	return &ec2.DescribeInstanceStatusOutput{}, nil
}

type flakyRDS struct {
	calls     int
	failUntil int
	err       error
}

func (m *flakyRDS) DescribeDBInstances(
	context.Context,
	*rds.DescribeDBInstancesInput,
	...func(*rds.Options),
) (*rds.DescribeDBInstancesOutput, error) {
	m.calls++
	if m.calls <= m.failUntil {
		return nil, m.err
	}
	return &rds.DescribeDBInstancesOutput{
		DBInstances: []rdstypes.DBInstance{{
			DBInstanceIdentifier: aws.String("test-db"),
			DBInstanceStatus:     aws.String("available"),
		}},
	}, nil
}

// healthyChecker は 3 つとも即成功するモックを組んだ Checker を返す。
func healthyChecker() (*Checker, *flakyELBV2, *flakyEC2, *flakyRDS) {
	alb := &flakyELBV2{}
	e2 := &flakyEC2{}
	db := &flakyRDS{}
	return &Checker{elbv2: alb, ec2cli: e2, rdsCli: db}, alb, e2, db
}

func wiringConfig() checkConfig {
	return checkConfig{
		TargetGroupARN: "arn:aws:elasticloadbalancing:ap-northeast-1:123456789012:targetgroup/tg/abc",
		InstanceIDs:    []string{"i-0123456789abcdef0"},
		DBIdentifier:   "test-db",
	}
}

// ── テスト ────────────────────────────────────────────────────

func TestRunHealthCheck_スロットリングはリトライして誤報を出さない(t *testing.T) {
	wiringRetrier(t, 4)

	checker, alb, _, _ := healthyChecker()
	alb.failUntil, alb.err = 2, retryTestThrottling

	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	if alb.calls != 3 {
		t.Errorf("DescribeTargetHealth の呼び出し回数 = %d, want 3（2 回リトライ）", alb.calls)
	}
	// ここが本題。スロットリングを吸収できていれば健全と報告されるはず。
	if !summary.Healthy {
		t.Error("スロットリングを吸収できておらず、健全なのに異常と報告している（誤報）")
	}
	if summary.ALB == nil || !summary.ALB.AllHealthy {
		t.Errorf("ALB の結果が取れていない: %+v", summary.ALB)
	}
}

func TestRunHealthCheck_リトライ不能なエラーは即座に返る(t *testing.T) {
	wiringRetrier(t, 4)

	checker, alb, _, _ := healthyChecker()
	// ValidationException は何度やっても通らない。粘ると Lambda の時間を無駄にする。
	alb.failUntil, alb.err = 99, retryTestAPIError("ValidationException", 0)

	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	if alb.calls != 1 {
		t.Errorf("DescribeTargetHealth の呼び出し回数 = %d, want 1（リトライしない）", alb.calls)
	}
	if summary.Healthy {
		t.Error("ALB が取得できていないのに健全と報告している")
	}
}

func TestRunHealthCheck_EC2もリトライする(t *testing.T) {
	wiringRetrier(t, 4)

	checker, _, e2, _ := healthyChecker()
	e2.failUntil, e2.err = 1, retryTestThrottling

	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	if e2.calls != 2 {
		t.Errorf("DescribeInstanceStatus の呼び出し回数 = %d, want 2", e2.calls)
	}
	if !summary.Healthy {
		t.Error("EC2 のスロットリングを吸収できていない（誤報）")
	}
}

func TestRunHealthCheck_RDSもリトライする(t *testing.T) {
	wiringRetrier(t, 4)

	checker, _, _, db := healthyChecker()
	db.failUntil, db.err = 1, retryTestThrottling

	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	if db.calls != 2 {
		t.Errorf("DescribeDBInstances の呼び出し回数 = %d, want 2", db.calls)
	}
	if !summary.Healthy {
		t.Error("RDS のスロットリングを吸収できていない（誤報）")
	}
}

func TestRunHealthCheck_リトライ時にログとメトリクスの両方が出る(t *testing.T) {
	wiringRetrier(t, 4)

	checker, alb, _, _ := healthyChecker()
	alb.failUntil, alb.err = 1, retryTestThrottling

	h := newRunTestHarness(t, checker)
	runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	// ログ側: RetryLogHook が操作名つきで出していること
	logs := h.logBuf.String()
	if !strings.Contains(logs, opDescribeTargetHealth) {
		t.Errorf("リトライのログに操作名が無い: %s", logs)
	}
	if !strings.Contains(logs, "リトライ") {
		t.Errorf("リトライのログが出ていない: %s", logs)
	}

	// メトリクス側: RetryMetricsHook が発火していること
	// OnRetry は 1 つしか持てないので、合成できていないとどちらかが落ちる。
	values := h.metricValues(t)
	if values["RetryAttempt"] != 1 {
		t.Errorf("RetryAttempt = %v, want 1", values["RetryAttempt"])
	}
	if _, ok := values["RetryDelay"]; !ok {
		t.Errorf("RetryDelay が記録されていない: %v", values)
	}
}

func TestRunHealthCheck_成功時はリトライしない(t *testing.T) {
	wiringRetrier(t, 4)

	checker, alb, e2, db := healthyChecker()
	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, h.metrics, wiringConfig())

	for name, got := range map[string]int{
		opDescribeTargetHealth:   alb.calls,
		opDescribeInstanceStatus: e2.calls,
		opDescribeDBInstances:    db.calls,
	} {
		if got != 1 {
			t.Errorf("%s の呼び出し回数 = %d, want 1", name, got)
		}
	}
	if !summary.Healthy {
		t.Error("全て正常なのに異常と報告している")
	}
	if values := h.metricValues(t); values["RetryAttempt"] != 0 {
		t.Errorf("リトライしていないのに RetryAttempt が記録されている: %v", values["RetryAttempt"])
	}
}

func TestWithHooks_メトリクスがnilでもログだけで動く(t *testing.T) {
	// handler はメトリクスの初期化に失敗すると metrics=nil で続行する。
	// その経路で nil 参照しないことを固定する。
	wiringRetrier(t, 3)

	checker, alb, _, _ := healthyChecker()
	alb.failUntil, alb.err = 1, retryTestThrottling

	h := newRunTestHarness(t, checker)
	summary := runHealthCheck(context.Background(), checker, h.logger, nil, wiringConfig())

	if alb.calls != 2 {
		t.Errorf("呼び出し回数 = %d, want 2（metrics が nil でもリトライする）", alb.calls)
	}
	if !summary.Healthy {
		t.Error("metrics が nil だとリトライが効かなくなっている")
	}
	if !strings.Contains(h.logBuf.String(), "リトライ") {
		t.Error("metrics が nil のときもログだけは出るべき")
	}
}
