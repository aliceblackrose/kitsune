package command

import (
	"fmt"
	"strconv"
)

func parseSnowflake(name string, kind Kind, raw string) (any, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != raw {
		return nil, fmt.Errorf("%w: %s must be a valid snowflake ID", ErrInvalid, name)
	}

	switch kind {
	case User:
		return UserID(raw), nil
	case Channel:
		return ChannelID(raw), nil
	case Role:
		return RoleID(raw), nil
	case Mentionable:
		return MentionableID(raw), nil
	case Attachment:
		return AttachmentID(raw), nil
	default:
		return nil, fmt.Errorf("%w: unsupported entity kind %d", ErrInvalid, kind)
	}
}
