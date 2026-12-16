package apply

import (
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func modelJob(required ...string) model.Job {
	return model.Job{Title: "Software Engineering Intern", Company: "Acme Robotics", Language: "en", SkillsRequired: required}
}

func profileAnswer(id, q, a string) profile.Answer {
	return profile.Answer{ID: id, Question: q, Answer: a}
}

func MasterTextForTest(p *profile.Profile, id string) string { return MasterText(p, id) }
