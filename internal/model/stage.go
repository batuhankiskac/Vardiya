package model

import "slices"

// The course of an application: "applied" -> "interview" -> an outcome. Every
// question of the kind "did the user apply?" or "did the employer answer?" is
// answered from these lists, in Go and in SQL alike, so that a new state is
// placed here once.
var (
	// AppliedStates are the states of a job the user has applied to.
	AppliedStates = []UserState{StateApplied, StateInterview, StateOffer, StateRejected}
	// OpenStates are the applied states an answer can still move on.
	OpenStates = []UserState{StateApplied, StateInterview}
	// AnsweredStates are the states an employer's answer leads to.
	AnsweredStates = []UserState{StateInterview, StateOffer, StateRejected}
)

// IsApplied reports whether the user has applied to a job in this state.
func (s UserState) IsApplied() bool { return slices.Contains(AppliedStates, s) }

// IsOpen reports whether the application can still get an answer.
func (s UserState) IsOpen() bool { return slices.Contains(OpenStates, s) }

// IsAnswer reports whether the move from s to the state to is an employer's answer.
func (s UserState) IsAnswer(to UserState) bool {
	return s.IsOpen() && slices.Contains(AnsweredStates, to)
}
