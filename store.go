package main

type Store struct {
	tasks map[int]*Task
	// pointer to change status
	nextID    int
	processor Processor // stores the TextAnalyzer{}
}

func NewStore(p Processor) *Store {
	return &Store{
		tasks:     make(map[int]*Task),
		nextID:    0,
		processor: p,
	}
}

func (s *Store) Create(input string) (*Task, error) {
	err := validate(input)
	if err != nil {
		return nil, err
	}
	s.nextID++
	t := &Task{ID: s.nextID, Input: input, Status: StatusPending}
	s.tasks[t.ID] = t
	return t, nil
}

func (s *Store) Get(id int) (*Task, error) {
	t, ok := s.tasks[id] // does this entry exists
	if !ok {
		return nil, ErrNotFound // to compare with errors.Is(err, ErrNotFound)
	}
	return t, nil
}

func (s *Store) Process(id int) error {
	t, err := s.Get(id)
	if err != nil {
		return err
	}
	err = t.transition(StatusProcessing)
	if err != nil {
		return err
	}
	res, err := s.processor.Process(t.Input)
	// s is Store that has a field processor in which stores another value
	// TextAnalyzer{} that has the Process method

	if err != nil {
		if terr := t.transition(StatusFailed); terr != nil {
			return terr
		}
		return err
	}
	t.Result = &res
	// res is the calculated Result{}
	//it is added to the task

	return t.transition(StatusCompleted)
}
