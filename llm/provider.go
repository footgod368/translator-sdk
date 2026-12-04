package llm

type Request struct {
	Model           string
	SystemPrompt    string
	UserPrompt      string
	EnableThinking  bool
	ReasoningEffort string
}

type Delta struct {
	Content          string
	ReasoningContent string
}

type Stream interface {
	Recv() (Delta, error)
	Close() error
}

type stringStream struct {
	recv  func() (Delta, error)
	close func() error
}

func (s *stringStream) Recv() (Delta, error) {
	return s.recv()
}

func (s *stringStream) Close() error {
	if s.close == nil {
		return nil
	}
	return s.close()
}
