package model

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// This marker belongs in the primary database and must follow backups. Never
// replace it on startup, including when an instance is being adopted.
type cubeInstance struct {
	Slot         int    `gorm:"primaryKey;autoIncrement:false"`
	InstanceUUID string `gorm:"column:instance_uuid;size:36;not null"`
	Proof        string `gorm:"size:64;not null"`
}

func (cubeInstance) TableName() string { return "cube_instance" }

func checkCubeInstance(db *gorm.DB) error {
	id := os.Getenv("CUBE_INSTANCE_UUID")
	key := os.Getenv("CUBE_INSTANCE_KEY")
	adopt := os.Getenv("CUBE_ADOPT_INSTANCE_UUID")
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return err
	}
	marked := slices.Contains(tables, "cube_instance")
	if !CubeConfigured() {
		if marked || id != "" || key != "" || adopt != "" {
			return errors.New("Cube instance requires Cube integration")
		}
		return nil
	}
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil || parsed.String() != id {
		return errors.New("invalid CUBE_INSTANCE_UUID")
	}
	secret, err := hex.DecodeString(key)
	if err != nil || len(secret) != 32 {
		return errors.New("invalid CUBE_INSTANCE_KEY")
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id))
	proof := mac.Sum(nil)
	if marked {
		var rows []cubeInstance
		if err := db.Limit(2).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Slot != 1 || rows[0].InstanceUUID != id || !hmac.Equal([]byte(rows[0].Proof), []byte(hex.EncodeToString(proof))) {
			return errors.New("Cube instance does not match the primary database")
		}
		return nil
	}

	// An unmarked, nonempty database must never be claimed by normal startup.
	if adopt != "" {
		if adopt != id || !slices.Contains(tables, "users") || !slices.Contains(tables, "options") {
			return errors.New("invalid legacy Cube AI database adoption")
		}
	} else if len(tables) != 0 {
		return errors.New("unmarked database requires verified offline adoption")
	}
	if err := db.Migrator().CreateTable(&cubeInstance{}); err != nil {
		return err
	}
	return db.Create(&cubeInstance{Slot: 1, InstanceUUID: id, Proof: hex.EncodeToString(proof)}).Error
}
