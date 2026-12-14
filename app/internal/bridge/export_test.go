// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

// WaitRun blocks until the run the Run window started has ended: Start answers while it is still going.
func (s *RunnerService) WaitRun() { s.going.Wait() }
