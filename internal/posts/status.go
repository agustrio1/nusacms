package posts

import "time"

var transitions = map[Status][]Status{
	StatusDraft:     {StatusPending, StatusScheduled, StatusPublished, StatusTrashed},
	StatusPending:   {StatusDraft, StatusScheduled, StatusPublished, StatusTrashed},
	StatusScheduled: {StatusDraft, StatusScheduled, StatusPublished, StatusTrashed},
	StatusPublished: {StatusDraft, StatusArchived, StatusTrashed},
	StatusArchived:  {StatusDraft, StatusPublished, StatusTrashed},
	StatusTrashed:   {},
}

// CanTransition: apakah status from boleh berpindah ke to.
func CanTransition(from, to Status) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// needsPublishPerm: status yang terlihat publik atau diatur editor.
func needsPublishPerm(s Status) bool {
	return s == StatusPublished || s == StatusScheduled || s == StatusArchived
}

func transitionNeedsPublish(from, to Status) bool {
	return needsPublishPerm(from) || needsPublishPerm(to)
}

const maxScheduleAhead = 5 * 366 * 24 * time.Hour

var earliestPublishDate = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// planPublish menentukan status dan published_at akhir untuk target
// published atau scheduled; target lain tidak mengubah published_at.
//
//   - scheduled: req wajib di masa depan.
//   - published tanpa req: pakai published_at lama jika sudah lewat, selain
//     itu sekarang.
//   - published dengan req di masa depan: menjadi scheduled.
//   - published dengan req di masa lalu: tanggal mundur (backdate).
func planPublish(target Status, curPub, req *time.Time, now time.Time) (Status, *time.Time, error) {
	switch target {
	case StatusScheduled:
		if req == nil || !req.After(now) {
			return "", nil, invalidf("waktu jadwal harus di masa depan")
		}
		if req.After(now.Add(maxScheduleAhead)) {
			return "", nil, invalidf("waktu jadwal terlalu jauh (maksimal 5 tahun)")
		}
		t := req.UTC()
		return StatusScheduled, &t, nil
	case StatusPublished:
		if req != nil {
			if req.After(now) {
				return planPublish(StatusScheduled, curPub, req, now)
			}
			if req.Before(earliestPublishDate) {
				return "", nil, invalidf("tanggal terbit tidak valid")
			}
			t := req.UTC()
			return StatusPublished, &t, nil
		}
		if curPub != nil && !curPub.After(now) {
			t := *curPub
			return StatusPublished, &t, nil
		}
		t := now.UTC()
		return StatusPublished, &t, nil
	default:
		return target, curPub, nil
	}
}
