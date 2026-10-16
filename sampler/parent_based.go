package sampler

type parentBased struct {
	root Sampler

	remoteSampled    Sampler
	remoteNotSampled Sampler
	localSampled     Sampler
	localNotSampled  Sampler
}

// ParentBasedOption overrides the sampler used for a given kind of parent.
type ParentBasedOption func(*parentBased)

// WithRemoteSampled sets the sampler used when the parent is remote and
// sampled. Default is AlwaysOn.
func WithRemoteSampled(s Sampler) ParentBasedOption {
	return func(pb *parentBased) { pb.remoteSampled = s }
}

// WithRemoteNotSampled sets the sampler used when the parent is remote and
// not sampled. Default is AlwaysOff.
func WithRemoteNotSampled(s Sampler) ParentBasedOption {
	return func(pb *parentBased) { pb.remoteNotSampled = s }
}

// WithLocalSampled sets the sampler used when the parent is local and
// sampled. Default is AlwaysOn.
func WithLocalSampled(s Sampler) ParentBasedOption {
	return func(pb *parentBased) { pb.localSampled = s }
}

// WithLocalNotSampled sets the sampler used when the parent is local and not
// sampled. Default is AlwaysOff.
func WithLocalNotSampled(s Sampler) ParentBasedOption {
	return func(pb *parentBased) { pb.localNotSampled = s }
}

// ParentBased returns a sampler following the decision of the parent span
// and delegating to root when the span has no parent. By default a span is
// sampled if and only if its parent is.
func ParentBased(root Sampler, opts ...ParentBasedOption) Sampler {
	var pb = parentBased{
		root:             root,
		remoteSampled:    AlwaysOn,
		remoteNotSampled: AlwaysOff,
		localSampled:     AlwaysOn,
		localNotSampled:  AlwaysOff,
	}

	for _, opt := range opts {
		opt(&pb)
	}

	return pb
}

func (pb parentBased) ShouldSample(p Parameters) Result {
	switch pc := p.ParentContext; {
	case !pc.IsValid():
		return pb.root.ShouldSample(p)
	case pc.Remote && pc.IsSampled():
		return pb.remoteSampled.ShouldSample(p)
	case pc.Remote:
		return pb.remoteNotSampled.ShouldSample(p)
	case pc.IsSampled():
		return pb.localSampled.ShouldSample(p)
	}

	return pb.localNotSampled.ShouldSample(p)
}
