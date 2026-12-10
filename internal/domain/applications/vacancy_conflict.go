package applications

import (
	"errors"

	"github.com/lib/pq"
)

func isRecruitmentVacancyConflict(err error) bool {
	var pgErr *pq.Error
	return errors.As(err, &pgErr) &&
		pgErr.Code == "23514" &&
		pgErr.Constraint == "recruitment_vacancy_available"
}
