// Guards for optional File parameters whose value was never touched by the
// operator. An untouched File parameter tracks an empty placeholder entry
// (e.g. {name: ""}) instead of a real file; uploading that placeholder to
// Mythic gets rejected with "Missing file in form" and aborts the whole
// submission (payload creation, tasking, saved instances). Call this before
// UploadTaskFile and fall back to the parameter's empty default when it
// returns false.
//
// A real picked file is a File API object (from an <input type="file"> or a
// dataTransfer drop), which always carries a numeric `size`.
export const isPickedFile = (value) => {
    return !!value && typeof value === "object" && typeof value.size === "number";
};
