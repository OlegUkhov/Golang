package main

import "fmt"

func main() {
	store := NewStore(TextAnalyzer{})
	if err := store.Start(3, 10); err != nil {
		fmt.Println("start error:", err)
		return
	}

	texts := []string{
		"Hello Go world",
		"Привет мир",
		"one\ntwo\nthree",
		"a b c d e",
		"foo bar baz",
		"go language",
		"concurrent processing",
	}

	var ids []int
	for _, text := range texts { // create tasks from texts []
		task, err := store.Create(text)
		if err != nil {
			fmt.Println("create error:", err)
			continue
		}
		if err := store.Submit(task.ID); err != nil { // just add tasks to the queue
			fmt.Println("submit error:", err)
			continue
		}
		ids = append(ids, task.ID)
	}

	store.Stop()

	for _, id := range ids { // show results of processed tasks
		task, err := store.Get(id) //get the snapshot with state after processing
		if err != nil {
			fmt.Println("get error:", err)
			continue
		}
		fmt.Printf("id=%d status=%s result=%+v\n", task.ID, task.Status, task.Result)
	}

	if len(ids) > 0 {
		if err := store.Submit(ids[0]); err != nil {
			fmt.Println("submit after stop:", err)
		}
	} // check if the submission is stopped after Stop()

	if _, err := store.Create("   "); err != nil {
		fmt.Println("empty input:", err)
	} // check empty input
}
