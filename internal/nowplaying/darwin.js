ObjC.import('Foundation');
function run() {
    var framework = $.NSBundle.bundleWithPath('/System/Library/PrivateFrameworks/MediaRemote.framework');
    if (!framework.load) throw new Error('MediaRemote could not be loaded');
    var request = $.NSClassFromString('MRNowPlayingRequest');
    if (request.isNil()) throw new Error('MediaRemote query is unavailable');
    var item = request.localNowPlayingItem;
    if (item.isNil()) return 'null';
    var metadata = item.nowPlayingInfo;
    if (metadata.isNil()) return 'null';
    function value(key) {
        var result = metadata.objectForKey('kMRMediaRemoteNowPlayingInfo' + key);
        return result.isNil() ? '' : ObjC.unwrap(result);
    }
    var path = request.localNowPlayingPlayerPath;
    var player = '';
    if (!path.isNil() && !path.client.isNil()) player = ObjC.unwrap(path.client.displayName) || '';
    return JSON.stringify({title: value('Title'), artist: value('Artist'), album: value('Album'),
        player: player, playing: Boolean(request.localIsPlaying)});
}
