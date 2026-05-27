///////////////////////////////////////////////////////////////////////////////
//
// rmweb/do_sync.go
// Mirror a reMarkable tablet folder tree to the local filesystem.

package main

import (
    "fmt"
    "os"
    "sort"
    "strings"
)

///////////////////////////////////////////////////////////////////////////////
//
// Recursively collect all expected local file paths under a folder UUID.
// Populates `expected` as a map of local_path -> uuid.

func collect_expected(
    the_files   map[string]DocInfo ,
    folder_uuid string ,
    expected    map[string]string ,
) {
    for uuid , info := range the_files {
        if info.parent == folder_uuid {
            if info.folder {
                collect_expected( the_files , uuid , expected )
            } else {
                if flag_dl_pdf {
                    expected[ info.full_name + ".pdf" ] = uuid
                }
                if flag_dl_rmdoc {
                    expected[ info.full_name + ".rmdoc" ] = uuid
                }
            }
        }
    }
}

///////////////////////////////////////////////////////////////////////////////
//
// Walk a local directory tree and remove managed files not listed in
// `expected`. After processing a sub-directory, remove it if it is now empty.
// Returns the number of files removed.

func remove_orphans( dir string , expected map[string]string ) int {

    removed := 0

    entries , err := os.ReadDir( dir )
    if err != nil {
        return 0 // directory doesn't exist yet, nothing to clean
    }

    for _ , entry := range entries {

        var path string
        if dir == "." {
            path = entry.Name()
        } else {
            path = dir + "/" + entry.Name()
        }

        if entry.IsDir() {

            removed += remove_orphans( path , expected )

            // Remove the directory if it is now empty
            remaining , _ := os.ReadDir( path )
            if len( remaining ) == 0 {
                fmt.Printf( "Removing    '%s/'\n" , path )
                os.Remove( path )
            }

        } else {

            // Only manage file types we are responsible for
            is_pdf   := strings.HasSuffix( path , ".pdf"   )
            is_rmdoc := strings.HasSuffix( path , ".rmdoc" )

            if ( flag_dl_pdf && is_pdf ) || ( flag_dl_rmdoc && is_rmdoc ) {
                if _ , ok := expected[ path ] ; ! ok {
                    fmt.Printf( "Removing    '%s'\n" , path )
                    os.Remove( path )
                    removed ++
                }
            }

        }
    }

    return removed
}

///////////////////////////////////////////////////////////////////////////////
//
// Mirror one or more tablet folders to the local filesystem.
//
//   Phase 1: download files present on the tablet but missing locally.
//   Phase 2: remove local managed files no longer present on the tablet,
//            then clean up any directories that become empty.

func do_sync( args ...string ) {

    ////////////////////////////////////////
    // Read the tablet's file tree

    the_files := read_files()

    // expected maps local_path -> uuid for every file that should exist locally
    expected  := make( map[string]string )

    // scan_dirs is the set of local directories to inspect for orphaned files
    scan_dirs := make( map[string]bool )

    ////////////////////////////////////////////////////////////
    // Build the expected set

    if len( args ) < 1 {

        ////////////////////////////////////////
        // No pattern: mirror the entire tablet.
        // Scan roots are the top-level tablet folder names.

        for uuid , info := range the_files {
            if ! info.folder {
                if flag_dl_pdf {
                    expected[ info.full_name + ".pdf" ] = uuid
                }
                if flag_dl_rmdoc {
                    expected[ info.full_name + ".rmdoc" ] = uuid
                }
            } else if info.parent == "" {
                scan_dirs[ info.full_name ] = true
            }
        }

    } else {

        ////////////////////////////////////////
        // Patterns provided: mirror each matched folder

        for _ , pattern := range args {

            look_for   := strings.ToLower( pattern )
            this_match := match_files( the_files , look_for )

            found_folder := false
            for _ , uuid := range this_match {
                if the_files[ uuid ].folder {
                    found_folder = true
                    scan_dirs[ the_files[ uuid ].full_name ] = true
                    collect_expected( the_files , uuid , expected )
                }
            }

            if ! found_folder {
                fmt.Printf( "WARNING: no matching folder found for '%s' — skipping\n" , pattern )
            }
        }

    }

    if len( scan_dirs ) == 0 {
        fmt.Println( "ERROR: no folders to sync" )
        os.Exit( 1 )
    }

    ////////////////////////////////////////////////////////////
    // Phase 1: download files on the tablet but missing locally

    var paths []string
    for path := range expected {
        paths = append( paths , path )
    }
    sort.Strings( paths )

    n_downloaded := 0
    n_uptodate   := 0

    for _ , local_path := range paths {
        uuid := expected[ local_path ]
        if file_exists( local_path ) {
            n_uptodate ++
            if flag_debug {
                fmt.Printf( "Up to date  '%s'\n" , local_path )
            }
        } else {
            n_downloaded ++
            if strings.HasSuffix( local_path , ".pdf" ) {
                download_pdf( uuid , local_path )
            } else {
                download_rmdoc( uuid , local_path )
            }
        }
    }

    ////////////////////////////////////////////////////////////
    // Phase 2: remove local files no longer on the tablet

    var dirs []string
    for dir := range scan_dirs {
        dirs = append( dirs , dir )
    }
    sort.Strings( dirs )

    n_removed := 0
    for _ , dir := range dirs {
        n_removed += remove_orphans( dir , expected )
    }

    ////////////////////////////////////////////////////////////
    // Summary

    fmt.Printf( "Sync complete: %d downloaded, %d removed, %d up to date\n" ,
        n_downloaded , n_removed , n_uptodate )

}
