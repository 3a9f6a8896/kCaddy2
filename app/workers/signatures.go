package workers

import (
	"context"
	"time"

	"github.com/riverqueue/river"
)

const (
	KindSignaturesTail   = "signatures.tail"
	KindSignaturesRetain = "signatures.retain"
)

type SignaturesTailArgs struct{}

func (SignaturesTailArgs) Kind() string { return KindSignaturesTail }

type SignaturesRetainArgs struct{}

func (SignaturesRetainArgs) Kind() string { return KindSignaturesRetain }

type signaturePeriodicSpec struct {
	args     river.JobArgs
	interval time.Duration
}

func signaturePeriodicSpecs() []signaturePeriodicSpec {
	return []signaturePeriodicSpec{
		{args: SignaturesTailArgs{}, interval: 5 * time.Second},
		{args: SignaturesRetainArgs{}, interval: time.Hour},
	}
}

// SignaturePeriodicJobs is the River periodic list for signatures.tail (5s) and signatures.retain (hourly).
func SignaturePeriodicJobs() []*river.PeriodicJob {
	opts := &river.PeriodicJobOpts{RunOnStart: true}
	jobs := make([]*river.PeriodicJob, 0, 2)
	for _, spec := range signaturePeriodicSpecs() {
		spec := spec
		jobs = append(jobs, river.NewPeriodicJob(
			river.PeriodicInterval(spec.interval),
			func() (river.JobArgs, *river.InsertOpts) {
				// Do not use UniqueOpts here: ByArgs+default ByState treats completed
				// jobs as duplicates and stops the 5s tail schedule after the first tick.
				return spec.args, nil
			},
			opts,
		))
	}
	return jobs
}

// PeriodicJobKinds returns the kinds registered on SignaturePeriodicJobs.
func PeriodicJobKinds() []string {
	specs := signaturePeriodicSpecs()
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.args.Kind())
	}
	return out
}

type SignaturesTailWorker struct {
	river.WorkerDefaults[SignaturesTailArgs]
}

func (w *SignaturesTailWorker) Work(ctx context.Context, job *river.Job[SignaturesTailArgs]) error {
	if signaturesTailFn == nil {
		return nil
	}
	return signaturesTailFn(ctx)
}

type SignaturesRetainWorker struct {
	river.WorkerDefaults[SignaturesRetainArgs]
}

func (w *SignaturesRetainWorker) Work(ctx context.Context, job *river.Job[SignaturesRetainArgs]) error {
	if signaturesRetainFn == nil {
		return nil
	}
	return signaturesRetainFn(ctx)
}
