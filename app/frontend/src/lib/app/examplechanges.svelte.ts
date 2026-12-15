// A count of the changes made to examples from this window (one added, saved, starred, copied or deleted). Examples are
// files, so the tree does not change when they do; the screens that show them (the replayer's feed) read this to know
// that what they listed is out of date.
class ExampleChanges {
  count = $state(0)
  /** Notes that an example changed. */
  noted = () => {
    this.count++
  }
}

export const exampleChanges = new ExampleChanges()
