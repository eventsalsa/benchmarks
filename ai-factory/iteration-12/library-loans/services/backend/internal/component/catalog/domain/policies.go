package domain

type CopyCheckedOutNotice struct {
	CopyID string
}

type CopyReturnedNotice struct {
	CopyID  string
	Damaged bool
}

func CopyCheckoutPolicy(notice CopyCheckedOutNotice) MarkCopyCheckedOut {
	return MarkCopyCheckedOut(notice)
}

func CopyReturnDispositionPolicy(notice CopyReturnedNotice) any {
	if notice.Damaged {
		return QuarantineCopy{CopyID: notice.CopyID, Reason: "returned damaged"}
	}
	return RestockCopy{CopyID: notice.CopyID}
}
